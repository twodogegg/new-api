package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/require"
)

func h3StatusChannel(t *testing.T, id int, response string) (*model.Channel, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		require.Equal(t, miniMaxH3StatusPath, request.URL.Path)
		require.Equal(t, "Bearer test-key", request.Header.Get("Authorization"))
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(response))
	}))
	t.Cleanup(server.Close)
	return &model.Channel{
		Id:      id,
		Type:    constant.ChannelTypeMiniMax,
		Key:     "test-key",
		BaseURL: &server.URL,
	}, server
}

func TestSelectMiniMaxH3ChannelPrefersIdleChannel(t *testing.T) {
	initDefaultHTTPClientFixture(t)
	busy, _ := h3StatusChannel(t, 1, `{"status":"ok","healthy":true,"running":1,"queued":0}`)
	idle, _ := h3StatusChannel(t, 2, `{"status":"ok","healthy":true,"running":0,"queued":3}`)

	selected := selectMiniMaxH3Channel(context.Background(), []*model.Channel{busy, idle}, busy)

	require.Equal(t, idle.Id, selected.Id)
}

func TestSelectMiniMaxH3ChannelUsesShortestQueueWhenAllBusy(t *testing.T) {
	initDefaultHTTPClientFixture(t)
	longQueue, _ := h3StatusChannel(t, 1, `{"status":"ok","healthy":true,"running":1,"queued":4}`)
	shortQueue, _ := h3StatusChannel(t, 2, `{"status":"ok","healthy":true,"running":1,"queued":1}`)

	selected := selectMiniMaxH3Channel(context.Background(), []*model.Channel{longQueue, shortQueue}, longQueue)

	require.Equal(t, shortQueue.Id, selected.Id)
}

func TestSelectMiniMaxH3ChannelRoundRobinsEqualLoads(t *testing.T) {
	initDefaultHTTPClientFixture(t)
	first, _ := h3StatusChannel(t, 10, `{"status":"ok","healthy":true,"running":0,"queued":0}`)
	second, _ := h3StatusChannel(t, 20, `{"status":"ok","healthy":true,"running":0,"queued":0}`)
	miniMaxH3RoundRobin.Store(0)

	selectedFirst := selectMiniMaxH3Channel(context.Background(), []*model.Channel{second, first}, first)
	selectedSecond := selectMiniMaxH3Channel(context.Background(), []*model.Channel{second, first}, first)

	require.Equal(t, first.Id, selectedFirst.Id)
	require.Equal(t, second.Id, selectedSecond.Id)
}

func TestSelectMiniMaxH3ChannelFallsBackWhenStatusIsUnavailable(t *testing.T) {
	initDefaultHTTPClientFixture(t)
	fallback, server := h3StatusChannel(t, 1, `{"status":"degraded","healthy":false,"running":0,"queued":0}`)
	server.Close()

	selected := selectMiniMaxH3Channel(context.Background(), []*model.Channel{fallback}, fallback)

	require.Same(t, fallback, selected)
}

func TestSelectMiniMaxH3ChannelFallsBackWhenAnyStatusIsUnavailable(t *testing.T) {
	initDefaultHTTPClientFixture(t)
	fallback, _ := h3StatusChannel(t, 1, `{"status":"ok","healthy":true,"running":0,"queued":0}`)
	unavailable, server := h3StatusChannel(t, 2, `{"status":"ok","healthy":true,"running":0,"queued":0}`)
	server.Close()

	selected := selectMiniMaxH3Channel(context.Background(), []*model.Channel{fallback, unavailable}, fallback)

	require.Same(t, fallback, selected)
}
