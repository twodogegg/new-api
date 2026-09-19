package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGetModelRequestTreatsVideoDeleteAsTaskOperation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodDelete, "/v1/videos/task_123", nil)
	ctx.Params = gin.Params{{Key: "task_id", Value: "task_123"}}

	request, shouldSelectChannel, err := getModelRequest(ctx)

	require.NoError(t, err)
	require.False(t, shouldSelectChannel)
	require.Empty(t, request.Model)
	relayMode, exists := ctx.Get("relay_mode")
	require.True(t, exists)
	require.Equal(t, relayconstant.RelayModeVideoFetchByID, relayMode)
}

func TestGetModelRequestTreatsSecondSamplingAsOriginTaskOperation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/videos/task_123/second-sampling", strings.NewReader(`{"model":"MiniMax-H3","target_resolution":"768P"}`))
	ctx.Request.Header.Set("Content-Type", "application/json")
	ctx.Params = gin.Params{{Key: "task_id", Value: "task_123"}}

	request, shouldSelectChannel, err := getModelRequest(ctx)

	require.NoError(t, err)
	require.False(t, shouldSelectChannel)
	require.Empty(t, request.Model)
	relayMode, exists := ctx.Get("relay_mode")
	require.True(t, exists)
	require.Equal(t, relayconstant.RelayModeVideoSubmit, relayMode)
}

func TestGetModelRequestTreatsVideoContinuationAsOriginTaskOperation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/videos/task_123/continue", strings.NewReader(`{"content":[{"type":"text","text":"继续前进"}],"duration":6}`))
	ctx.Request.Header.Set("Content-Type", "application/json")
	ctx.Params = gin.Params{{Key: "task_id", Value: "task_123"}}

	request, shouldSelectChannel, err := getModelRequest(ctx)

	require.NoError(t, err)
	require.False(t, shouldSelectChannel)
	require.Empty(t, request.Model)
	relayMode, exists := ctx.Get("relay_mode")
	require.True(t, exists)
	require.Equal(t, relayconstant.RelayModeVideoSubmit, relayMode)
}
