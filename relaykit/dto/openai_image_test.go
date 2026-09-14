package dto

import (
	"testing"

	kitutil "github.com/QuantumNous/new-api/relaykit/relayconvert/kitutil"
	"github.com/stretchr/testify/require"
)

func TestImageRequestPreservesVPImageFields(t *testing.T) {
	input := []byte(`{
		"model":"dola-seedream-5-0-pro-260628-ep",
		"prompt":"一只猫",
		"aspect_ratio":"16:9"
	}`)

	var request ImageRequest
	require.NoError(t, kitutil.Unmarshal(input, &request))

	output, err := kitutil.Marshal(request)
	require.NoError(t, err)
	require.JSONEq(t, string(input), string(output))
}
