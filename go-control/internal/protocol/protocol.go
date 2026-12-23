package protocol

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode"
)

const (
	Version              = "1"
	MaxRequestBytes      = 20 << 20
	MaxResponseBytes     = 1 << 20
	MaxIDLength          = 128
	MaxMessages          = 64
	MaxParts             = 128
	MaxTextBytes         = 64 << 10
	MaxResponseTextBytes = 256 << 10
	MaxImageBytes        = 8 << 20
	MaxErrorBytes        = 4 << 10
)

// Request and Response define the versioned NDJSON contract shared by the Go
// host and language-agnostic plugins. Media payloads use base64 in Data.
type Request struct {
	ProtocolVersion string    `json:"protocol_version"`
	ID              string    `json:"id"`
	Messages        []Message `json:"messages"`
}

type Message struct {
	Role    string        `json:"role"`
	Content []ContentPart `json:"content"`
}

type ContentPart struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	MIMEType string `json:"mime_type,omitempty"`
	Data     string `json:"data,omitempty"`
	URL      string `json:"url,omitempty"`
}

type Response struct {
	ProtocolVersion string  `json:"protocol_version"`
	ID              string  `json:"id"`
	Message         Message `json:"message,omitempty"`
	Error           string  `json:"error,omitempty"`
}

func DecodeRequest(data []byte) (Request, error) {
	if len(data) > MaxRequestBytes {
		return Request{}, fmt.Errorf("request exceeds %d bytes", MaxRequestBytes)
	}
	var request Request
	if err := decodeStrict(data, &request); err != nil {
		return Request{}, fmt.Errorf("decode request: %w", err)
	}
	if err := ValidateRequest(request); err != nil {
		return Request{}, err
	}
	return request, nil
}

func DecodeResponse(data []byte) (Response, error) {
	if len(data) > MaxResponseBytes {
		return Response{}, fmt.Errorf("response exceeds %d bytes", MaxResponseBytes)
	}
	var response Response
	if err := decodeStrict(data, &response); err != nil {
		return Response{}, fmt.Errorf("decode response: %w", err)
	}
	return response, nil
}

func ValidateRequest(request Request) error {
	if request.ProtocolVersion != Version {
		return fmt.Errorf("unsupported protocol version %q", request.ProtocolVersion)
	}
	if !validID(request.ID) {
		return fmt.Errorf("id must be 1-%d printable characters", MaxIDLength)
	}
	if len(request.Messages) == 0 || len(request.Messages) > MaxMessages {
		return fmt.Errorf("messages must contain 1-%d entries", MaxMessages)
	}

	totalParts := 0
	for messageIndex, message := range request.Messages {
		if message.Role != "system" && message.Role != "user" && message.Role != "assistant" {
			return fmt.Errorf("messages[%d].role %q is not supported", messageIndex, message.Role)
		}
		if len(message.Content) == 0 {
			return fmt.Errorf("messages[%d].content must not be empty", messageIndex)
		}
		totalParts += len(message.Content)
		if totalParts > MaxParts {
			return fmt.Errorf("request may contain at most %d content parts", MaxParts)
		}
		for partIndex, part := range message.Content {
			if err := validateRequestPart(part); err != nil {
				return fmt.Errorf("messages[%d].content[%d]: %w", messageIndex, partIndex, err)
			}
		}
	}
	return nil
}

func ValidateResponse(response Response, expectedID string) error {
	if response.ProtocolVersion != Version {
		return fmt.Errorf("unsupported response protocol version %q", response.ProtocolVersion)
	}
	if response.ID != expectedID {
		return fmt.Errorf("response id does not match request")
	}
	if len(response.Error) > MaxErrorBytes {
		return fmt.Errorf("plugin error exceeds %d bytes", MaxErrorBytes)
	}
	if response.Error != "" {
		if response.Message.Role != "" || response.Message.Content != nil {
			return fmt.Errorf("error response must not include a message")
		}
		return nil
	}
	if response.Message.Role != "assistant" {
		return fmt.Errorf("response message role must be assistant")
	}
	if len(response.Message.Content) == 0 {
		return fmt.Errorf("response message content must not be empty")
	}
	totalTextBytes := 0
	for partIndex, part := range response.Message.Content {
		if part.Type != "text" {
			return fmt.Errorf("response content[%d] must be text", partIndex)
		}
		if part.MIMEType != "" || part.Data != "" || part.URL != "" {
			return fmt.Errorf("response content[%d] contains fields not allowed for text", partIndex)
		}
		if len(part.Text) > MaxTextBytes {
			return fmt.Errorf("response content[%d] exceeds %d text bytes", partIndex, MaxTextBytes)
		}
		totalTextBytes += len(part.Text)
		if totalTextBytes > MaxResponseTextBytes {
			return fmt.Errorf("response text exceeds %d bytes", MaxResponseTextBytes)
		}
	}
	return nil
}

func decodeStrict(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		if err == nil {
			return fmt.Errorf("multiple JSON values")
		}
		return err
	}
	return nil
}

func validateRequestPart(part ContentPart) error {
	switch part.Type {
	case "text":
		if part.MIMEType != "" || part.Data != "" || part.URL != "" {
			return fmt.Errorf("text part contains fields not allowed for text")
		}
		if len(part.Text) > MaxTextBytes {
			return fmt.Errorf("text exceeds %d bytes", MaxTextBytes)
		}
	case "image":
		if part.Text != "" || part.URL != "" {
			return fmt.Errorf("image parts require base64 data and do not accept text or URL")
		}
		if part.MIMEType != "image/jpeg" && part.MIMEType != "image/png" &&
			part.MIMEType != "image/gif" && part.MIMEType != "image/webp" {
			return fmt.Errorf("unsupported image MIME type %q", part.MIMEType)
		}
		if part.Data == "" || len(part.Data) > base64.StdEncoding.EncodedLen(MaxImageBytes) {
			return fmt.Errorf("image data must be base64 encoding of at most %d bytes", MaxImageBytes)
		}
		if strings.ContainsAny(part.Data, "\r\n") {
			return fmt.Errorf("image data must use single-line base64")
		}
		decoded, err := base64.StdEncoding.Strict().DecodeString(part.Data)
		if err != nil || len(decoded) > MaxImageBytes {
			return fmt.Errorf("image data must be valid base64 encoding of at most %d bytes", MaxImageBytes)
		}
	default:
		return fmt.Errorf("unsupported content type %q", part.Type)
	}
	return nil
}

func validID(id string) bool {
	if len(id) == 0 || len(id) > MaxIDLength {
		return false
	}
	for _, character := range id {
		if unicode.IsControl(character) {
			return false
		}
	}
	return true
}
