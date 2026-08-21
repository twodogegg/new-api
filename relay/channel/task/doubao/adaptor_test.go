package doubao

import (
	"testing"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConvertToRequestPayloadSupportsVideoGenerationsFields(t *testing.T) {
	payload, err := (&TaskAdaptor{}).convertToRequestPayload(&relaycommon.TaskSubmitReq{
		Model:       "doubao-seedance-2.0",
		Prompt:      "edit the video",
		Video:       "https://example.com/reference.mp4",
		Duration:    5,
		Resolution:  "720p",
		AspectRatio: "16:9",
	})
	require.NoError(t, err)
	require.NotNil(t, payload.Duration)
	assert.Equal(t, 5, int(*payload.Duration))
	assert.Equal(t, "720p", payload.Resolution)
	assert.Equal(t, "16:9", payload.Ratio)
	require.Len(t, payload.Content, 2)
	assert.Equal(t, "video_url", payload.Content[0].Type)
	require.NotNil(t, payload.Content[0].VideoURL)
	assert.Equal(t, "https://example.com/reference.mp4", payload.Content[0].VideoURL.URL)
}
