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
	payload := `{"input_image":["` + largeImage + `"],"extra.payload":"` + largeImage + `","short":"` + shortValue + `","data":[{"b64_json":"QUFB","bytesBase64Encoded":"QUFB"}],"reference":"data:image/png;base64,QUFB"}`

	redacted := RedactBase64ImagePayloads(payload)
	require.NotContains(t, redacted, largeImage)
	require.Contains(t, redacted, "base64 image data omitted")
	assert.NotContains(t, redacted, `"b64_json":"QUFB"`)
	assert.NotContains(t, redacted, `"bytesBase64Encoded":"QUFB"`)
	assert.NotContains(t, redacted, "data:image/png;base64,QUFB")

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

	const smallPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aC9sAAAAASUVORK5CYII="
	assert.NotContains(t, RedactBase64ImagePayloads(`{"images":["`+smallPNG+`"]}`), smallPNG)
	assert.True(t, IsBase64ImagePayload(smallPNG))
}
