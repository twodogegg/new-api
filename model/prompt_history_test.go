package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestCapturePromptRequestDeduplicatesBlocksAndGroupsClientSession(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&PromptSession{}, &PromptRequest{}, &PromptBlock{}, &PromptRequestBlock{}))
	previousDB, previousEnabled, previousInitialized := DB, common.PromptHistoryEnabled, common.PromptHistorySettingsInitialized
	DB = db
	common.PromptHistoryEnabled = true
	common.PromptHistorySettingsInitialized = true
	t.Cleanup(func() {
		DB, common.PromptHistoryEnabled, common.PromptHistorySettingsInitialized = previousDB, previousEnabled, previousInitialized
	})

	base := PromptCapture{SessionKey: "client-session", ClientSessionID: "client-session", Source: "client", UserID: 7, RequestID: "request-1", Endpoint: "/v1/chat/completions", ModelName: "gpt-test", RawBody: `{ "messages": [] }`, PromptSummary: "hello", UserTurnCount: 1, Blocks: []PromptBlockInput{{Role: "user", Kind: "text", Content: "hello", UserInput: true}}}
	require.NoError(t, CapturePromptRequest(base))
	base.RequestID = "request-2"
	require.NoError(t, CapturePromptRequest(base))

	var sessions []PromptSession
	var requests []PromptRequest
	var blocks []PromptBlock
	var refs []PromptRequestBlock
	require.NoError(t, db.Find(&sessions).Error)
	require.NoError(t, db.Find(&requests).Error)
	require.NoError(t, db.Find(&blocks).Error)
	require.NoError(t, db.Find(&refs).Error)
	assert.Len(t, sessions, 1)
	assert.Len(t, requests, 2)
	assert.Len(t, blocks, 1)
	assert.Len(t, refs, 2)
	assert.Equal(t, 2, sessions[0].RequestCount)
	assert.Equal(t, 1, sessions[0].UserTurnCount)
}

func TestCapturePromptRequestIsNoopWhenDisabled(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&PromptSession{}, &PromptRequest{}, &PromptBlock{}, &PromptRequestBlock{}))
	previousDB, previousEnabled := DB, common.PromptHistoryEnabled
	DB = db
	common.PromptHistoryEnabled = false
	t.Cleanup(func() { DB, common.PromptHistoryEnabled = previousDB, previousEnabled })
	require.NoError(t, CapturePromptRequest(PromptCapture{SessionKey: "disabled", RawBody: `{"prompt":"secret"}`}))
	var count int64
	require.NoError(t, db.Model(&PromptRequest{}).Count(&count).Error)
	assert.Zero(t, count)
}

func TestIsPromptHistoryLLMEndpointExcludesMediaAndTasks(t *testing.T) {
	assert.True(t, IsPromptHistoryLLMEndpoint("/v1/chat/completions"))
	assert.True(t, IsPromptHistoryLLMEndpoint("/v1/responses"))
	assert.True(t, IsPromptHistoryLLMEndpoint("/v1beta/models/gemini:generateContent"))
	assert.False(t, IsPromptHistoryLLMEndpoint("/v1/images/generations"))
	assert.False(t, IsPromptHistoryLLMEndpoint("/v1/videos"))
	assert.False(t, IsPromptHistoryLLMEndpoint("/v1/tasks/minimax-h3"))
}
