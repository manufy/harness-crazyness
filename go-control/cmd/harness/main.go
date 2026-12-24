package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"example.com/go-control/internal/protocol"
)

var startedAt = time.Now()
var errRequestTooLarge = errors.New("request exceeds configured limit")

func logLine(level, color, message string) {
	timestamp := time.Now().UTC().Format(time.RFC3339Nano)
	elapsed := time.Since(startedAt).Round(time.Millisecond)
	fmt.Fprintf(os.Stderr, "\033[%sm[%s] [%s] %-7s %s — %s\033[0m\n", color, timestamp, elapsed, level, message, strings.TrimSpace(message))
}

func logInfo(message string)    { logLine("INFO", "36", message) }
func logLoad(message string)    { logLine("LOAD", "35", message) }
func logRun(message string)     { logLine("RUN", "34", message) }
func logSuccess(message string) { logLine("OK", "32", message) }
func logError(message string)   { logLine("ERROR", "31", message) }

func main() {
	logInfo("Inicio del harness")
	text := flag.String("text", "Hola", "texto que se enviará al modelo")
	requestFile := flag.String("request", "", "archivo JSON con una petición multimodal")
	expertID := flag.String("expert", "", "ID del experto configurado en el directorio de perfiles")
	expertsDir := flag.String("experts-dir", "experts", "directorio de perfiles de expertos")
	missionFile := flag.String("mission", "", "archivo JSON con una secuencia explícita de expertos")
	evaluationFile := flag.String("eval", "", "archivo JSON con una suite de evaluaciones")
	traceFile := flag.String("trace-file", "", "archivo JSONL para registrar metadatos de ejecución sin contenido")
	listExperts := flag.Bool("list-experts", false, "mostrar los perfiles de expertos disponibles")
	serveAPI := flag.Bool("serve", false, "iniciar la API HTTP local para el frontend")
	listenAddress := flag.String("listen", "127.0.0.1:8080", "dirección loopback de la API local")
	flag.Parse()

	if *serveAPI {
		if *missionFile != "" || *evaluationFile != "" || *traceFile != "" {
			fatal(errors.New("--mission, --eval y --trace-file solo están disponibles en modo CLI, no con --serve"))
		}
		if err := serveExpertAPI(*listenAddress, *expertsDir); err != nil {
			fatal(err)
		}
		return
	}

	if *evaluationFile != "" {
		if *missionFile != "" || *requestFile != "" || *expertID != "" || hasPluginCommand(os.Args[1:]) {
			fatal(errors.New("--eval no se puede combinar con --mission, --request, --expert ni un comando de plugin"))
		}
		if err := runEvaluationFile(*evaluationFile, *expertsDir, *traceFile); err != nil {
			fatal(err)
		}
		return
	}

	if *missionFile != "" {
		if *requestFile != "" || *expertID != "" || hasPluginCommand(os.Args[1:]) {
			fatal(errors.New("--mission no se puede combinar con --request, --expert ni un comando de plugin"))
		}
		if err := runMissionFile(*missionFile, *expertsDir, *text, *traceFile); err != nil {
			fatal(err)
		}
		return
	}

	if *listExperts {
		if *traceFile != "" {
			fatal(errors.New("--trace-file no se puede combinar con --list-experts"))
		}
		profiles, err := listExpertProfiles(*expertsDir)
		if err != nil {
			fatal(err)
		}
		for _, profile := range profiles {
			provider := profile.Provider
			if profile.Model != "" {
				provider += " (" + profile.Model + ")"
			}
			fmt.Printf("%s\t%s\t%s\n", profile.ID, profile.Name, provider)
		}
		return
	}

	logLoad("Cargando petición")
	request, err := loadRequest(*requestFile, *text)
	if err != nil {
		fatal(err)
	}
	logLoad(fmt.Sprintf("Petición cargada: protocolo=%s partes=%d", request.ProtocolVersion, countParts(request)))

	var command string
	var args []string
	var pluginEnv []string
	var selectedProfile *ExpertProfile
	if *expertID != "" {
		if hasPluginCommand(os.Args[1:]) {
			fatal(errors.New("--expert no se puede combinar con un comando de plugin después de --"))
		}
		profile, err := loadExpertProfile(*expertsDir, *expertID)
		if err != nil {
			fatal(err)
		}
		selectedProfile = &profile
		request, err = applyExpertProfile(request, profile)
		if err != nil {
			fatal(err)
		}
		command, args, err = expertPlugin(profile)
		if err != nil {
			fatal(err)
		}
		pluginEnv, err = expertPluginEnvironment(profile)
		if err != nil {
			fatal(err)
		}
		logLoad(fmt.Sprintf("Experto seleccionado: %s (%s)", profile.ID, profile.Name))
	} else {
		command, args = pluginCommand(os.Args[1:])
		pluginEnv = pluginEnvironment(args)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if os.Getenv("GITHUB_ACTIONS") != "" {
		fmt.Fprintln(os.Stderr, "::group::Resultado del plugin")
	}
	logRun(fmt.Sprintf("Ejecutando plugin: %s", safeLog(filepath.Base(command))))
	response, pluginElapsed, err := executePluginRequest(ctx, command, args, pluginEnv, request)
	if *traceFile != "" {
		outcome := "success"
		if err != nil {
			outcome = "error"
		}
		pluginName := filepath.Base(command)
		if len(args) > 0 {
			pluginName = filepath.Base(args[0])
		}
		if traceErr := appendExecutionTrace(*traceFile, request, response, pluginElapsed, outcome, pluginName, selectedProfile, traceContext{}); traceErr != nil {
			if err != nil {
				fatal(fmt.Errorf("%v; además, %w", err, traceErr))
			}
			fatal(traceErr)
		}
	}
	if err != nil {
		if os.Getenv("GITHUB_ACTIONS") != "" {
			fmt.Fprintln(os.Stderr, "::endgroup::")
		}
		fatal(err)
	}

	textParts := 0
	for _, part := range response.Message.Content {
		if part.Type == "text" {
			textParts++
		}
	}
	logSuccess(fmt.Sprintf("Respuesta válida: %d parte(s) de texto — plugin=%s duración=%s", textParts, safeLog(filepath.Base(command)), pluginElapsed))
	if os.Getenv("GITHUB_ACTIONS") != "" {
		fmt.Fprintln(os.Stderr, "::endgroup::")
	}

	for _, part := range response.Message.Content {
		if part.Type == "text" {
			fmt.Println(part.Text)
		}
	}
	logSuccess(fmt.Sprintf("Ejecución finalizada correctamente — duración total=%s", time.Since(startedAt).Round(time.Millisecond)))
}

func runPlugin(ctx context.Context, command string, args []string, payload []byte) (limitedBuffer, error) {
	return runPluginWithEnvironment(ctx, command, args, payload, pluginEnvironment(args))
}

func runPluginWithEnvironment(ctx context.Context, command string, args []string, payload []byte, environment []string) (limitedBuffer, error) {
	cmd := exec.CommandContext(ctx, command, args...)
	cmd.Stdin = bytes.NewReader(payload)
	cmd.Stderr = io.Discard
	cmd.Env = environment
	output := limitedBuffer{limit: protocol.MaxResponseBytes}
	cmd.Stdout = &output
	err := cmd.Run()
	return output, err
}

func executePluginRequest(ctx context.Context, command string, args, environment []string, request protocol.Request) (protocol.Response, time.Duration, error) {
	payload, err := json.Marshal(request)
	if err != nil {
		return protocol.Response{}, 0, fmt.Errorf("codificar petición: %w", err)
	}
	if len(payload) > protocol.MaxRequestBytes {
		return protocol.Response{}, 0, fmt.Errorf("%w: %d bytes", errRequestTooLarge, len(payload))
	}
	payload = append(payload, '\n')

	started := time.Now()
	output, err := runPluginWithEnvironment(ctx, command, args, payload, environment)
	elapsed := time.Since(started).Round(time.Millisecond)
	if err != nil {
		return protocol.Response{}, elapsed, fmt.Errorf("ejecutar plugin %q tras %s: %w", command, elapsed, err)
	}
	if output.overflow {
		return protocol.Response{}, elapsed, fmt.Errorf("la salida del plugin supera el límite de %d bytes", protocol.MaxResponseBytes)
	}

	response, err := protocol.DecodeResponse(bytes.TrimSpace(output.data.Bytes()))
	if err != nil {
		return protocol.Response{}, elapsed, fmt.Errorf("respuesta JSON inválida del plugin tras %s: %w", elapsed, err)
	}
	if err := protocol.ValidateResponse(response, request.ID); err != nil {
		return protocol.Response{}, elapsed, err
	}
	if response.Error != "" {
		return protocol.Response{}, elapsed, errors.New(response.Error)
	}
	return response, elapsed, nil
}

func hasPluginCommand(arguments []string) bool {
	for _, argument := range arguments {
		if argument == "--" {
			return true
		}
	}
	return false
}

func countParts(request protocol.Request) int {
	total := 0
	for _, message := range request.Messages {
		total += len(message.Content)
	}
	return total
}

func loadRequest(path, text string) (protocol.Request, error) {
	if path != "" {
		file, err := os.Open(path)
		if err != nil {
			return protocol.Request{}, fmt.Errorf("leer petición: %w", err)
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, protocol.MaxRequestBytes+1))
		if err != nil {
			return protocol.Request{}, fmt.Errorf("leer petición: %w", err)
		}
		if len(data) > protocol.MaxRequestBytes {
			return protocol.Request{}, fmt.Errorf("la petición supera el límite de %d bytes", protocol.MaxRequestBytes)
		}
		request, err := protocol.DecodeRequest(data)
		if err != nil {
			return protocol.Request{}, fmt.Errorf("validar petición: %w", err)
		}
		return request, nil
	}
	request := protocol.Request{
		ProtocolVersion: protocol.Version,
		ID:              "hello-1",
		Messages: []protocol.Message{{
			Role:    "user",
			Content: []protocol.ContentPart{{Type: "text", Text: text}},
		}},
	}
	if err := protocol.ValidateRequest(request); err != nil {
		return protocol.Request{}, err
	}
	return request, nil
}

func pluginCommand(arguments []string) (string, []string) {
	for i, argument := range arguments {
		if argument == "--" && i+1 < len(arguments) {
			return arguments[i+1], arguments[i+2:]
		}
	}
	python := os.Getenv("PYTHON")
	if python == "" {
		python = "python3"
	}
	return python, []string{"plugins/mock/main.py"}
}

func fatal(err error) {
	message := safeLog(strings.TrimSpace(err.Error()))
	logError(message)
	if os.Getenv("GITHUB_ACTIONS") != "" {
		_, _ = fmt.Fprintf(os.Stderr, "::error::harness: %s\n", escapeWorkflowCommand(message))
	}
	logError(fmt.Sprintf("Ejecución fallida — duración total=%s", time.Since(startedAt).Round(time.Millisecond)))
	os.Exit(1)
}

func safeLog(message string) string {
	return strings.Map(func(character rune) rune {
		if character < ' ' || character == 0x7f {
			return ' '
		}
		return character
	}, message)
}

func escapeWorkflowCommand(message string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A").Replace(message)
}

func pluginEnvironment(args []string) []string {
	allowed := []string{"PATH"}
	if len(args) > 0 {
		script := filepath.ToSlash(filepath.Clean(args[0]))
		switch {
		case script == "plugins/openrouter/main.py" || strings.HasSuffix(script, "/plugins/openrouter/main.py"):
			allowed = append(allowed, "OPENROUTER_API_KEY", "OPENROUTER_MODEL", "OPENROUTER_URL", "OPENROUTER_SITE_URL", "OPENROUTER_APP_NAME")
		case script == "plugins/openai-compatible/main.py" || strings.HasSuffix(script, "/plugins/openai-compatible/main.py"):
			allowed = append(allowed, "LLM_API_KEY", "LLM_BASE_URL", "LLM_MODEL")
		case script == "plugins/ollama/main.py" || strings.HasSuffix(script, "/plugins/ollama/main.py"):
			allowed = append(allowed, "OLLAMA_MODEL", "OLLAMA_URL")
		}
	}
	environment := make([]string, 0, len(allowed))
	for _, name := range allowed {
		if value, ok := os.LookupEnv(name); ok {
			environment = append(environment, name+"="+value)
		}
	}
	return environment
}

type limitedBuffer struct {
	data     bytes.Buffer
	limit    int
	overflow bool
}

func (buffer *limitedBuffer) Write(data []byte) (int, error) {
	remaining := buffer.limit - buffer.data.Len()
	if len(data) > remaining {
		buffer.overflow = true
		if remaining > 0 {
			_, _ = buffer.data.Write(data[:remaining])
		}
		return len(data), nil
	}
	return buffer.data.Write(data)
}
