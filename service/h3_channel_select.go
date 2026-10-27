package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
)

const miniMaxH3StatusPath = "/v1/h3/status"

type miniMaxH3Status struct {
	Status  string `json:"status"`
	Healthy bool   `json:"healthy"`
	Running int    `json:"running"`
	Queued  int    `json:"queued"`
}

type miniMaxH3ChannelLoad struct {
	channel *model.Channel
	status  miniMaxH3Status
}

type miniMaxH3Selection struct {
	group   string
	retry   int
	channel *model.Channel
}

var miniMaxH3RoundRobin atomic.Uint64

func getSatisfiedChannel(param *RetryParam, group string, retry int) (*model.Channel, error) {
	isUnifiedVideo := param.RequestPath == "/v1/videos"
	if isUnifiedVideo {
		if value, exists := common.GetContextKey(param.Ctx, constant.ContextKeyMiniMaxH3Selection); exists {
			if selection, ok := value.(miniMaxH3Selection); ok && selection.group == group && selection.retry == retry {
				return selection.channel, nil
			}
		}
	}

	filters := GetChannelConstraints(param.Ctx).Filters
	var fallback *model.Channel
	var err error
	used := param.Ctx.GetStringSlice("use_channel")
	_, pinned, _ := GetChannelConstraints(param.Ctx).ResolvedPin()
	if len(used) > 0 && !pinned {
		excluded := make([]int, 0, len(used))
		for _, value := range used {
			if id, err := strconv.Atoi(value); err == nil {
				excluded = append(excluded, id)
			}
		}
		candidateFilters := append([]dto.ChannelFilter(nil), filters...)
		candidateFilters = append(candidateFilters, dto.ChannelFilter{Kind: dto.FilterExcludeChannels, ExcludedChannelIDs: excluded})
		fallback, err = model.GetRandomSatisfiedChannel(group, param.ModelName, 0, candidateFilters)
		if err != nil {
			return nil, err
		}
		if fallback != nil {
			// Keep H3 load selection within the same untried candidate pool.
			filters = candidateFilters
		}
	}
	if fallback == nil {
		// Preserve existing retries when every eligible channel has been tried.
		fallback, err = model.GetRandomSatisfiedChannel(group, param.ModelName, retry, filters)
	}
	if err != nil || fallback == nil || !isUnifiedVideo || fallback.Type != constant.ChannelTypeMiniMax {
		return fallback, err
	}

	channels, err := model.GetAllSatisfiedChannels(group, param.ModelName, filters)
	if err != nil {
		return nil, err
	}
	selected := selectMiniMaxH3Channel(param.Ctx.Request.Context(), channels, fallback)
	common.SetContextKey(param.Ctx, constant.ContextKeyMiniMaxH3Selection, miniMaxH3Selection{
		group: group, retry: retry, channel: selected,
	})
	logger.LogDebug(param.Ctx, "MiniMax H3 load-aware channel selected: channel_id=%d", selected.Id)
	return selected, nil
}

func selectMiniMaxH3Channel(ctx context.Context, channels []*model.Channel, fallback *model.Channel) *model.Channel {
	results := make(chan miniMaxH3ChannelLoad, len(channels))
	var waitGroup sync.WaitGroup
	var statusUnavailable atomic.Bool
	for _, channel := range channels {
		if channel.Type != constant.ChannelTypeMiniMax {
			continue
		}
		waitGroup.Add(1)
		go func(channel *model.Channel) {
			defer waitGroup.Done()
			status, err := fetchMiniMaxH3Status(ctx, channel)
			if err != nil {
				logger.LogDebug(nil, "MiniMax H3 channel status unavailable: channel_id=%d error=%s", channel.Id, err.Error())
				statusUnavailable.Store(true)
				return
			}
			results <- miniMaxH3ChannelLoad{channel: channel, status: status}
		}(channel)
	}
	waitGroup.Wait()
	close(results)

	loads := make([]miniMaxH3ChannelLoad, 0, len(channels))
	for load := range results {
		loads = append(loads, load)
	}
	if len(loads) == 0 || statusUnavailable.Load() {
		return fallback
	}

	hasIdle := false
	for _, load := range loads {
		if load.status.Running == 0 {
			hasIdle = true
			break
		}
	}
	minQueued := int(^uint(0) >> 1)
	best := make([]*model.Channel, 0, len(loads))
	for _, load := range loads {
		if hasIdle && load.status.Running != 0 {
			continue
		}
		if load.status.Queued < minQueued {
			minQueued = load.status.Queued
			best = best[:0]
		}
		if load.status.Queued == minQueued {
			best = append(best, load.channel)
		}
	}
	sort.Slice(best, func(i, j int) bool { return best[i].Id < best[j].Id })
	index := (miniMaxH3RoundRobin.Add(1) - 1) % uint64(len(best))
	return best[index]
}

func fetchMiniMaxH3Status(ctx context.Context, channel *model.Channel) (miniMaxH3Status, error) {
	var status miniMaxH3Status
	baseURL := strings.TrimRight(channel.GetBaseURL(), "/")
	if baseURL == "" {
		return status, errors.New("base URL is empty")
	}
	keys := channel.GetKeys()
	if len(keys) == 0 || strings.TrimSpace(keys[0]) == "" {
		return status, errors.New("API key is empty")
	}

	requestCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, baseURL+miniMaxH3StatusPath, nil)
	if err != nil {
		return status, err
	}
	request.Header.Set("Authorization", "Bearer "+keys[0])

	settings := channel.GetSetting()
	client, err := GetHttpClientWithProxySettings(settings.Proxy, settings)
	if err != nil {
		return status, err
	}
	response, err := client.Do(request)
	if err != nil {
		return status, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return status, fmt.Errorf("status endpoint returned HTTP %d", response.StatusCode)
	}
	if err = common.DecodeJson(response.Body, &status); err != nil {
		return status, err
	}
	if status.Status != "ok" || !status.Healthy || status.Running < 0 || status.Queued < 0 {
		return status, errors.New("status endpoint returned an invalid load state")
	}
	return status, nil
}
