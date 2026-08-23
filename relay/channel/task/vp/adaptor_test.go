package vp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newVPContext(body string) (*gin.Context, *relaycommon.RelayInfo) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	info := &relaycommon.RelayInfo{
		ChannelMeta:     &relaycommon.ChannelMeta{ChannelBaseUrl: defaultBaseURL},
		TaskRelayInfo:   &relaycommon.TaskRelayInfo{},
		OriginModelName: "dreamina-seedance-2-0-mini-hc",
	}
	info.UpstreamModelName = "dreamina-seedance-2-0-mini-hc"
	return c, info
}

func TestTaskAdaptorAcceptsVolcengineContent(t *testing.T) {
	c, info := newVPContext(`{
		"model":"dreamina-seedance-2-0-mini-hc",
		"content":[
			{"type":"text","text":"让 @image1 中的人物自然转身"},
			{"type":"image_url","role":"reference_image","image_url":{"url":"https://example.com/person.png"}}
		],
		"duration":4,
		"ratio":"16:9",
		"resolution":"480p"
	}`)
	defer common.CleanupBodyStorage(c)

	taskErr := (&TaskAdaptor{}).ValidateRequestAndSetAction(c, info)

	require.Nil(t, taskErr)
	request, err := relaycommon.GetTaskRequest(c)
	require.NoError(t, err)
	assert.Equal(t, "让 @image1 中的人物自然转身", request.Prompt)
	assert.Equal(t, "16:9", request.Ratio)
}

func TestTaskAdaptorRejectsUnsupportedFrameRole(t *testing.T) {
	c, info := newVPContext(`{
		"model":"dreamina-seedance-2-0-mini-hc",
		"content":[
			{"type":"text","text":"从首帧自然过渡"},
			{"type":"image_url","role":"first_frame","image_url":{"url":"https://example.com/first.png"}}
		],
		"duration":4,
		"ratio":"16:9",
		"resolution":"480p"
	}`)
	defer common.CleanupBodyStorage(c)

	taskErr := (&TaskAdaptor{}).ValidateRequestAndSetAction(c, info)

	require.NotNil(t, taskErr)
	assert.Equal(t, "unsupported_parameter", taskErr.Code)
}
