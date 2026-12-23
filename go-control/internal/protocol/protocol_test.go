package protocol

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestDecodeRequestValidatesContract(t *testing.T) {
	tests := []struct {
		name string
		data string
		want string
	}{
		{
			name: "valid text",
			data: `{"protocol_version":"1","id":"request-1","messages":[{"role":"user","content":[{"type":"text","text":"hello"}]}]}`,
		},
		{
			name: "unknown field",
			data: `{"protocol_version":"1","id":"request-1","unexpected":true,"messages":[{"role":"user","content":[{"type":"text","text":"hello"}]}]}`,
			want: "unknown field",
		},
		{
			name: "unsupported modality",
			data: `{"protocol_version":"1","id":"request-1","messages":[{"role":"user","content":[{"type":"audio","data":"AA=="}]}]}`,
			want: "unsupported content type",
		},
		{
			name: "trailing JSON",
			data: `{"protocol_version":"1","id":"request-1","messages":[{"role":"user","content":[{"type":"text","text":"hello"}]}]} {}`,
			want: "multiple JSON values",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := DecodeRequest([]byte(test.data))
			if test.want == "" && err != nil {
				t.Fatalf("DecodeRequest() error = %v", err)
			}
			if test.want != "" && (err == nil || !strings.Contains(err.Error(), test.want)) {
				t.Fatalf("DecodeRequest() error = %v, want substring %q", err, test.want)
			}
		})
	}
}

func TestDecodeRequestBoundsAndValidatesImageData(t *testing.T) {
	validImage := `{"protocol_version":"1","id":"image-1","messages":[{"role":"user","content":[{"type":"image","mime_type":"image/png","data":"` +
		base64.StdEncoding.EncodeToString([]byte("image")) + `"}]}]}`
	if _, err := DecodeRequest([]byte(validImage)); err != nil {
		t.Fatalf("DecodeRequest(valid image) error = %v", err)
	}

	invalidImage := strings.Replace(validImage, base64.StdEncoding.EncodeToString([]byte("image")), "not-base64!", 1)
	if _, err := DecodeRequest([]byte(invalidImage)); err == nil {
		t.Fatal("DecodeRequest(invalid image) succeeded")
	}

	tooLarge := Request{
		ProtocolVersion: Version,
		ID:              "large",
		Messages: []Message{{
			Role: "user",
			Content: []ContentPart{{
				Type: "text",
				Text: strings.Repeat("x", MaxTextBytes+1),
			}},
		}},
	}
	if err := ValidateRequest(tooLarge); err == nil {
		t.Fatal("ValidateRequest(oversized text) succeeded")
	}
}

func TestValidateResponseRejectsMismatchedAndAmbiguousResponses(t *testing.T) {
	response := Response{
		ProtocolVersion: Version,
		ID:              "different-id",
		Message: Message{
			Role:    "assistant",
			Content: []ContentPart{{Type: "text", Text: "ok"}},
		},
	}
	if err := ValidateResponse(response, "request-id"); err == nil {
		t.Fatal("ValidateResponse(mismatched id) succeeded")
	}

	response.ID = "request-id"
	response.Error = "failed"
	if err := ValidateResponse(response, "request-id"); err == nil {
		t.Fatal("ValidateResponse(error with message) succeeded")
	}
}
