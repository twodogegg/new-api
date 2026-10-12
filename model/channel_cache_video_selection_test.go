package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChannelMatchesFilterForUnifiedVideoKeepsOnlyUnifiedVideoChannels(t *testing.T) {
	filter := dto.ChannelFilter{Kind: dto.FilterRequestPath, RequestPath: "/v1/videos"}

	assert.False(t, channelMatchesFilter(&Channel{Id: 1, Type: constant.ChannelTypeOpenAI}, "seedance-2.0-mini", filter))
	assert.True(t, channelMatchesFilter(&Channel{Id: 2, Type: constant.ChannelTypeNoToken}, "seedance-2.0-mini", filter))
	assert.True(t, channelMatchesFilter(&Channel{Id: 3, Type: constant.ChannelTypeMAIToken}, "seedance-2.0-mini", filter))
	assert.True(t, channelMatchesFilter(&Channel{Id: 4, Type: constant.ChannelTypeVP}, "seedance-2.0-mini", filter))
	assert.True(t, channelMatchesFilter(&Channel{Id: 5, Type: constant.ChannelTypeMiniMax}, "seedance-2.0-mini", filter))

	filters := []dto.ChannelFilter{
		{Kind: dto.FilterRequestPath, RequestPath: "/v1/videos", TaskPluginKey: "doubao"},
		{Kind: dto.FilterTaskPluginIdentity, TaskPluginKey: "doubao", TaskPluginChannelTypes: []int{constant.ChannelTypeDoubaoVideo}},
	}
	bound := `{"task_plugin_key":"doubao"}`
	unbound := `{"task_plugin_key":"sora"}`
	for _, tc := range []struct {
		name    string
		channel Channel
		want    bool
	}{
		{"plugin", Channel{Type: constant.ChannelTypeTaskPlugin, Setting: &bound}, true},
		{"gateway", Channel{Type: constant.ChannelTypeNewAPI, Setting: &bound}, true},
		{"legacy", Channel{Type: constant.ChannelTypeDoubaoVideo}, true},
		{"wrong plugin", Channel{Type: constant.ChannelTypeTaskPlugin, Setting: &unbound}, false},
		{"unbound gateway", Channel{Type: constant.ChannelTypeNewAPI}, false},
		{"unrelated channel", Channel{Type: constant.ChannelTypeOpenAI}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			allowed, _ := ChannelSatisfiesFilters(&tc.channel, "doubao-seedance-2-0-260128", filters)
			assert.Equal(t, tc.want, allowed)
		})
	}
}

func TestGetAllSatisfiedChannelsIgnoresPriority(t *testing.T) {
	originalCacheEnabled := common.MemoryCacheEnabled
	originalGroups := group2model2channels
	originalChannels := channelsIDM
	common.MemoryCacheEnabled = true
	highPriority := int64(10)
	lowPriority := int64(0)
	group2model2channels = map[string]map[string][]int{
		"default": {"MiniMax-H3": {1, 2}},
	}
	channelsIDM = map[int]*Channel{
		1: {Id: 1, Type: constant.ChannelTypeMiniMax, Priority: &highPriority},
		2: {Id: 2, Type: constant.ChannelTypeMiniMax, Priority: &lowPriority},
	}
	t.Cleanup(func() {
		common.MemoryCacheEnabled = originalCacheEnabled
		group2model2channels = originalGroups
		channelsIDM = originalChannels
	})

	channels, err := GetAllSatisfiedChannels("default", "MiniMax-H3", nil)

	require.NoError(t, err)
	require.Len(t, channels, 2)
	assert.Equal(t, []int{1, 2}, []int{channels[0].Id, channels[1].Id})
}
