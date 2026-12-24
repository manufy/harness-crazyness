package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"example.com/go-control/internal/protocol"
)

const maxConcurrentAPIRequests = 2

type expertAPI struct {
	expertsDir  string
	missionsDir string
	staticDir   string
	active      chan struct{}
	runExpert   func(context.Context, ExpertProfile, protocol.Request) (protocol.Response, error)
}

type publicExpert struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Provider     string   `json:"provider"`
	Model        string   `json:"model,omitempty"`
	Capabilities []string `json:"capabilities"`
}

type chatRequest struct {
	ExpertID string             `json:"expert_id"`
	Messages []protocol.Message `json:"messages"`
}

type chatResponse struct {
	ExpertID  string           `json:"expert_id"`
	RequestID string           `json:"request_id"`
	Message   protocol.Message `json:"message"`
}

func newExpertAPI(expertsDir string) *expertAPI {
	return &expertAPI{
		expertsDir:  expertsDir,
		missionsDir: "missions",
		staticDir:   "web/dist",
		active:      make(chan struct{}, maxConcurrentAPIRequests),
		runExpert:   executeExpert,
	}
}

func serveExpertAPI(address, expertsDir string) error {
	if !isLoopbackListenAddress(address) {
		return fmt.Errorf("API listen address %q must be a loopback address", address)
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("listen for expert API: %w", err)
	}
	server := &http.Server{
		Handler:           newExpertAPI(expertsDir).handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      maxMissionDuration + 5*time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	logInfo(fmt.Sprintf("API local de expertos disponible en http://%s", listener.Addr()))
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve expert API: %w", err)
	}
	return nil
}

func isLoopbackListenAddress(address string) bool {
	host, _, err := net.SplitHostPort(address)
	if err != nil || host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (api *expertAPI) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/experts", api.handleExperts)
	mux.HandleFunc("POST /api/chat", api.handleChat)
	mux.HandleFunc("POST /api/missions/incident-response", api.handleIncidentMission)
	mux.Handle("GET /", http.FileServer(http.Dir(api.staticDir)))
	return api.withCORS(mux)
}

func (api *expertAPI) withCORS(next http.Handler) http.Handler {
	allowedOrigins := map[string]struct{}{
		"http://localhost:4321": {},
		"http://127.0.0.1:4321": {},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			_, allowed := allowedOrigins[origin]
			if !allowed && !isSameLoopbackOrigin(origin, r.Host) {
				writeAPIError(w, http.StatusForbidden, "origin is not allowed")
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.Header().Add("Vary", "Origin")
		}
		if r.Method == http.MethodOptions {
			if r.URL.Path != "/api/experts" && r.URL.Path != "/api/chat" &&
				r.URL.Path != "/api/missions/incident-response" {
				http.NotFound(w, r)
				return
			}
			if origin == "" {
				writeAPIError(w, http.StatusForbidden, "origin is required for preflight")
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isSameLoopbackOrigin(origin, host string) bool {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Scheme != "http" || parsed.Host != host || parsed.User != nil ||
		parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return false
	}
	hostname := parsed.Hostname()
	if strings.EqualFold(hostname, "localhost") {
		return true
	}
	ip := net.ParseIP(hostname)
	return ip != nil && ip.IsLoopback()
}

func (api *expertAPI) handleExperts(w http.ResponseWriter, r *http.Request) {
	profiles, err := listExpertProfiles(api.expertsDir)
	if err != nil {
		logError("No se pudieron cargar los perfiles de expertos: " + safeLog(err.Error()))
		writeAPIError(w, http.StatusInternalServerError, "expert profiles are unavailable")
		return
	}
	experts := make([]publicExpert, 0, len(profiles))
	for _, profile := range profiles {
		experts = append(experts, publicExpert{
			ID:           profile.ID,
			Name:         profile.Name,
			Description:  profile.Description,
			Provider:     profile.Provider,
			Model:        profile.Model,
			Capabilities: profile.Capabilities,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"experts": experts})
}

func (api *expertAPI) handleChat(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeAPIError(w, http.StatusUnsupportedMediaType, "content type must be application/json")
		return
	}
	var request chatRequest
	if err := decodeChatRequest(r.Body, &request); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, errRequestTooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		writeAPIError(w, status, err.Error())
		return
	}
	if err := validateChatMessages(request.Messages); err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	profile, err := loadExpertProfile(api.expertsDir, request.ExpertID)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeAPIError(w, http.StatusNotFound, "expert profile not found")
		} else {
			writeAPIError(w, http.StatusUnprocessableEntity, "expert profile is invalid")
		}
		return
	}
	id, err := newRequestID()
	if err != nil {
		logError("No se pudo generar el ID de petición: " + safeLog(err.Error()))
		writeAPIError(w, http.StatusInternalServerError, "could not create request")
		return
	}
	select {
	case api.active <- struct{}{}:
	default:
		writeAPIError(w, http.StatusTooManyRequests, "expert service is busy; retry shortly")
		return
	}
	defer func() { <-api.active }()

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	expertRequest := protocol.Request{
		ProtocolVersion: protocol.Version,
		ID:              id,
		Messages:        request.Messages,
	}
	response, err := api.runExpert(ctx, profile, expertRequest)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			writeAPIError(w, http.StatusGatewayTimeout, "expert response timed out")
			return
		}
		logError(fmt.Sprintf("Falló la ejecución del experto %s: %s", profile.ID, safeLog(err.Error())))
		if errors.Is(err, errRequestTooLarge) {
			writeAPIError(w, http.StatusRequestEntityTooLarge, "request or expert response exceeds configured limits")
			return
		}
		writeAPIError(w, http.StatusBadGateway, "expert execution failed")
		return
	}
	writeJSON(w, http.StatusOK, chatResponse{
		ExpertID:  profile.ID,
		RequestID: id,
		Message:   response.Message,
	})
}

func decodeChatRequest(body io.Reader, target *chatRequest) error {
	data, err := io.ReadAll(io.LimitReader(body, protocol.MaxRequestBytes+1))
	if err != nil {
		return fmt.Errorf("read request: %w", err)
	}
	if len(data) > protocol.MaxRequestBytes {
		return fmt.Errorf("%w: %d bytes", errRequestTooLarge, len(data))
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("invalid JSON request: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		if err == nil {
			return fmt.Errorf("request must contain one JSON value")
		}
		return fmt.Errorf("invalid trailing JSON: %w", err)
	}
	return nil
}

func validateChatMessages(messages []protocol.Message) error {
	if len(messages) == 0 || len(messages) >= protocol.MaxMessages {
		return fmt.Errorf("messages must contain 1-%d entries", protocol.MaxMessages-1)
	}
	for i, message := range messages {
		if message.Role != "user" && message.Role != "assistant" {
			return fmt.Errorf("messages[%d].role must be user or assistant", i)
		}
		for j, part := range message.Content {
			if part.Type != "text" {
				return fmt.Errorf("messages[%d].content[%d] must be text", i, j)
			}
		}
	}
	if messages[len(messages)-1].Role != "user" {
		return fmt.Errorf("last message must be from the user")
	}
	return protocol.ValidateRequest(protocol.Request{
		ProtocolVersion: protocol.Version,
		ID:              "web-chat-validation",
		Messages:        messages,
	})
}

func newRequestID() (string, error) {
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("generate request ID: %w", err)
	}
	return "web-" + hex.EncodeToString(random), nil
}

func writeAPIError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		logError("No se pudo codificar respuesta de API: " + safeLog(err.Error()))
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if _, err := w.Write(append(data, '\n')); err != nil {
		logError("No se pudo escribir respuesta de API: " + safeLog(err.Error()))
	}
}
