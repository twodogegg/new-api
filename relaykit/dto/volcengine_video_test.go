package dto

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestVolcengineVideoTaskMapsInternalStatuses(t *testing.T) {
	tests := map[string]string{
		"SUBMITTED":   VolcengineVideoStatusQueued,
		"QUEUED":      VolcengineVideoStatusQueued,
		"IN_PROGRESS": VolcengineVideoStatusProcessing,
		"SUCCESS":     VolcengineVideoStatusSucceeded,
		"FAILURE":     VolcengineVideoStatusFailed,
	}
	for status, expected := range tests {
		t.Run(status, func(t *testing.T) {
			video := NewVolcengineVideoTask()
			video.SetStatus(status)
			assert.Equal(t, expected, video.Status)
		})
	}
}
