package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFilterChannelsForUnifiedVideoKeepsOnlyUnifiedVideoChannels(t *testing.T) {
	originalChannels := channelsIDM
	channelsIDM = map[int]*Channel{
		1: {Id: 1, Type: constant.ChannelTypeOpenAI},
		2: {Id: 2, Type: constant.ChannelTypeNoToken},
		3: {Id: 3, Type: constant.ChannelTypeMAIToken},
		4: {Id: 4, Type: constant.ChannelTypeVP},
		5: {Id: 5, Type: constant.ChannelTypeMiniMax},
	}
	t.Cleanup(func() {
		channelsIDM = originalChannels
	})

	assert.Equal(t, []int{2, 3, 4, 5}, filterChannelsByRequestPathAndModel([]int{1, 2, 3, 4, 5}, "/v1/videos", "seedance-2.0-mini"))
}

func TestGetAllSatisfiedChannelsIgnoresPriority(t *testing.T) {
	originalCacheEnabled := common.MemoryCacheEnabled
	originalGroups := group2model2channels
	originalChannels := channelsIDM
	common.MemoryCacheEnabled = true
	highPriority := int64(10)
	lowPriority := int64(0)
	group2model2channels = map[string]map[string][]int{
		"default": {constant.MiniMaxH3ModelName: {1, 2}},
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

	channels, err := GetAllSatisfiedChannels("default", constant.MiniMaxH3ModelName, "/v1/videos")

	require.NoError(t, err)
	require.Len(t, channels, 2)
	assert.Equal(t, []int{1, 2}, []int{channels[0].Id, channels[1].Id})
}
