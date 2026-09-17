package controller

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestImageLogPayloadDisplayRedaction(t *testing.T) {
	longBase64 := strings.Repeat("aGVsbG8=", 200) // 1600 chars of valid base64
	longDataUrl := "data:image/png;base64," + longBase64

	tests := []struct {
		name        string
		payload     string
		wantOmitted bool
		wantUntouch []string // substrings that must survive verbatim
	}{
		{
			name:        "empty payload",
			payload:     "",
			wantOmitted: false,
			wantUntouch: []string{""},
		},
		{
			name:        "invalid json returned as is",
			payload:     "upstream exploded",
			wantOmitted: false,
			wantUntouch: []string{"upstream exploded"},
		},
		{
			name:        "data url in request body is replaced",
			payload:     `{"model":"gpt-image-1","image":"` + longDataUrl + `","n":2}`,
			wantOmitted: true,
			wantUntouch: []string{`"model":"gpt-image-1"`, `"n":2`},
		},
		{
			name:        "raw b64_json in response body is replaced",
			payload:     `{"data":[{"b64_json":"` + longBase64 + `"}],"created":1756000000}`,
			wantOmitted: true,
			wantUntouch: []string{`"created":1756000000`},
		},
		{
			name:        "short base64-like strings survive",
			payload:     `{"size":"1024x1024","quality":"aGVsbG8="}`,
			wantOmitted: false,
			wantUntouch: []string{`"quality":"aGVsbG8="`},
		},
		{
			name:        "image urls survive",
			payload:     `{"data":[{"url":"https://cdn.example.com/img/` + strings.Repeat("ab", 600) + `.png"}]}`,
			wantOmitted: false,
			wantUntouch: []string{"https://cdn.example.com/img/"},
		},
		{
			name:        "nested array entries are replaced",
			payload:     `{"input_image":["` + longDataUrl + `","` + longDataUrl + `"]}`,
			wantOmitted: true,
			wantUntouch: []string{`"input_image"`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := common.RedactBase64ImagePayloads(tt.payload)
			if tt.wantOmitted {
				require.Contains(t, got, "base64 image data omitted")
				require.NotContains(t, got, longBase64)
				require.NotContains(t, got, "data:image/png;base64,")
			}
			for _, want := range tt.wantUntouch {
				assert.Contains(t, got, want)
			}
		})
	}
}

func TestParseImageDataUrl(t *testing.T) {
	mediaType, payload, ok := parseImageDataUrl("data:image/png;base64,aGVsbG8=")
	require.True(t, ok)
	assert.Equal(t, "image/png", mediaType)
	assert.Equal(t, "aGVsbG8=", payload)

	_, _, ok = parseImageDataUrl("https://cdn.example.com/a.png")
	assert.False(t, ok)

	_, _, ok = parseImageDataUrl("data:image/png;base64,")
	assert.False(t, ok)
}

func TestIsBase64ImagePayload(t *testing.T) {
	assert.True(t, common.IsBase64ImagePayload(strings.Repeat("QUJD", 300)))
	assert.True(t, common.IsBase64ImagePayload("data:image/jpeg;base64,"+strings.Repeat("QUJD", 300)))
	assert.False(t, common.IsBase64ImagePayload(strings.Repeat("QUJD", 10)))          // too short
	assert.False(t, common.IsBase64ImagePayload(strings.Repeat("hello world ", 200))) // not base64 charset
}
