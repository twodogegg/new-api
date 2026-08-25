package controller

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay"
	"github.com/QuantumNous/new-api/relay/channel"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

type upstreamTaskCancellation struct {
	TaskID string `json:"task_id"`
	Action string `json:"action"`
	Status string `json:"status"`
}

type videoTaskCancellationResponse struct {
	ID     string `json:"id"`
	Action string `json:"action"`
	Status string `json:"status"`
}

func CancelVideoTask(c *gin.Context) {
	taskID := strings.TrimSpace(c.Param("task_id"))
	if taskID == "" {
		respondTaskError(c, service.TaskErrorWrapperLocal(fmt.Errorf("task_id is required"), "invalid_request", http.StatusBadRequest))
		return
	}

	task, exists, err := model.GetByTaskId(c.GetInt("id"), taskID)
	if err != nil {
		respondTaskError(c, service.TaskErrorWrapper(err, "get_task_failed", http.StatusInternalServerError))
		return
	}
	if !exists || task == nil {
		respondTaskError(c, service.TaskErrorWrapperLocal(fmt.Errorf("task not found"), "task_not_found", http.StatusNotFound))
		return
	}

	channelModel, err := model.GetChannelById(task.ChannelId, true)
	if err != nil {
		respondTaskError(c, service.TaskErrorWrapper(err, "get_channel_failed", http.StatusInternalServerError))
		return
	}
	if channelModel.Type != constant.ChannelTypeMiniMax || task.Platform != constant.TaskPlatformMiniMaxV2 {
		respondTaskError(c, service.TaskErrorWrapperLocal(fmt.Errorf("task cancellation is not supported for this video channel"), "task_cancellation_not_supported", http.StatusNotImplemented))
		return
	}

	adaptor, ok := relay.GetTaskAdaptor(task.Platform).(channel.TaskCancellationAdaptor)
	if !ok {
		respondTaskError(c, service.TaskErrorWrapperLocal(fmt.Errorf("task cancellation is not supported for this video channel"), "task_cancellation_not_supported", http.StatusNotImplemented))
		return
	}

	key := task.PrivateData.Key
	if key == "" {
		key = channelModel.Key
	}
	resp, err := adaptor.CancelTask(channelModel.GetBaseURL(), key, task.GetUpstreamTaskID(), channelModel.GetSetting().Proxy)
	if err != nil {
		respondTaskError(c, service.TaskErrorWrapper(err, "cancel_task_failed", http.StatusBadGateway))
		return
	}
	if resp == nil || resp.Body == nil {
		respondTaskError(c, service.TaskErrorWrapperLocal(fmt.Errorf("upstream task cancellation returned an empty response"), "cancel_task_failed", http.StatusBadGateway))
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		respondTaskError(c, service.TaskErrorWrapper(err, "read_cancel_response_failed", http.StatusBadGateway))
		return
	}
	if resp.StatusCode != http.StatusOK {
		var upstreamError struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := common.Unmarshal(body, &upstreamError); err == nil && strings.TrimSpace(upstreamError.Error.Message) != "" {
			respondTaskError(c, service.TaskErrorWrapperLocal(fmt.Errorf("%s", common.MaskSensitiveInfo(upstreamError.Error.Message)), "cancel_task_failed", resp.StatusCode))
			return
		}
		respondTaskError(c, service.TaskErrorWrapperLocal(fmt.Errorf("upstream task cancellation failed"), "cancel_task_failed", resp.StatusCode))
		return
	}

	var upstream upstreamTaskCancellation
	if err := common.Unmarshal(body, &upstream); err != nil {
		respondTaskError(c, service.TaskErrorWrapper(err, "invalid_cancel_response", http.StatusBadGateway))
		return
	}
	if upstream.TaskID != "" && upstream.TaskID != task.GetUpstreamTaskID() {
		respondTaskError(c, service.TaskErrorWrapperLocal(fmt.Errorf("invalid upstream cancellation response"), "invalid_cancel_response", http.StatusBadGateway))
		return
	}

	snapshot := task.Snapshot()
	oldStatus := task.Status
	shouldRefund := false
	switch upstream.Action {
	case "cancel":
		if upstream.Status != "cancelled" {
			respondTaskError(c, service.TaskErrorWrapperLocal(fmt.Errorf("invalid upstream cancellation response"), "invalid_cancel_response", http.StatusBadGateway))
			return
		}
		task.Status = model.TaskStatusFailure
		task.FailReason = "cancelled by user"
		shouldRefund = task.Quota != 0
	case "delete":
		switch upstream.Status {
		case "succeeded":
			task.Status = model.TaskStatusSuccess
		case "failed", "expired":
			task.Status = model.TaskStatusFailure
			task.FailReason = "upstream task record deleted"
			shouldRefund = task.Quota != 0
		default:
			respondTaskError(c, service.TaskErrorWrapperLocal(fmt.Errorf("invalid upstream deletion response"), "invalid_cancel_response", http.StatusBadGateway))
			return
		}
	default:
		respondTaskError(c, service.TaskErrorWrapperLocal(fmt.Errorf("invalid upstream cancellation response"), "invalid_cancel_response", http.StatusBadGateway))
		return
	}

	task.Progress = "100%"
	if task.FinishTime == 0 || oldStatus != task.Status {
		task.FinishTime = time.Now().Unix()
	}
	if !snapshot.Equal(task.Snapshot()) {
		won, err := task.UpdateWithStatus(oldStatus)
		if err != nil {
			respondTaskError(c, service.TaskErrorWrapper(err, "update_task_failed", http.StatusInternalServerError))
			return
		}
		if !won {
			respondTaskError(c, service.TaskErrorWrapperLocal(fmt.Errorf("task state changed while cancellation was processed upstream"), "task_state_changed", http.StatusConflict))
			return
		}
	}

	if shouldRefund {
		service.RefundTaskQuota(c.Request.Context(), task, task.FailReason)
	}

	c.JSON(http.StatusOK, videoTaskCancellationResponse{
		ID:     task.TaskID,
		Action: upstream.Action,
		Status: upstream.Status,
	})
}
