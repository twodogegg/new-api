package model

import (
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/stretchr/testify/assert"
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
