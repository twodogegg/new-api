package common

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRedactBase64ImagePayloads(t *testing.T) {
	largeImage := "data:image/png;base64," + strings.Repeat("QUJD", 300)
	shortValue := strings.Repeat("QUJD", 10)
	payload := `{"input_image":["` + largeImage + `"],"extra.payload":"` + largeImage + `","short":"` + shortValue + `"}`

	redacted := RedactBase64ImagePayloads(payload)
	require.NotContains(t, redacted, largeImage)
	require.Contains(t, redacted, "base64 image data omitted")

	var result struct {
		InputImage   []string `json:"input_image"`
		ExtraPayload string   `json:"extra.payload"`
		Short        string   `json:"short"`
	}
	require.NoError(t, Unmarshal([]byte(redacted), &result))
	require.Len(t, result.InputImage, 1)
	assert.Contains(t, result.InputImage[0], "base64 image data omitted")
	assert.Contains(t, result.ExtraPayload, "base64 image data omitted")
	assert.Equal(t, shortValue, result.Short)
}
