package controller

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func GetPromptHistoryConfig(c *gin.Context) {
	common.ApiSuccess(c, gin.H{"enabled": common.PromptHistoryEnabled})
}

func UpdatePromptHistoryConfig(c *gin.Context) {
	var request struct {
		Enabled *bool `json:"enabled" binding:"required"`
	}
	if err := c.ShouldBindJSON(&request); err != nil || request.Enabled == nil {
		common.ApiErrorMsg(c, "enabled is required")
		return
	}
	if err := model.UpdateOption("PromptHistoryEnabled", strconv.FormatBool(*request.Enabled)); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"enabled": common.PromptHistoryEnabled})
}

func GetPromptHistorySessions(c *gin.Context) {
	page := common.GetPageQuery(c)
	tokenID, _ := strconv.Atoi(c.Query("token_id"))
	startAt, _ := strconv.ParseInt(c.Query("start_at"), 10, 64)
	endAt, _ := strconv.ParseInt(c.Query("end_at"), 10, 64)
	sessions, total, err := model.ListPromptSessions(model.PromptSessionQuery{
		ModelName: c.Query("model_name"), Username: c.Query("username"), TokenID: tokenID,
		Search: c.Query("search"), SessionID: c.Query("session_id"), StartAt: startAt, EndAt: endAt,
	}, page.GetStartIdx(), page.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	page.SetTotal(int(total))
	page.SetItems(sessions)
	common.ApiSuccess(c, page)
}

func GetPromptHistorySession(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "prompt session not found"})
		return
	}
	session, requests, err := model.GetPromptSession(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "prompt session not found"})
			return
		}
		common.ApiError(c, err)
		return
	}
	for i := range requests {
		// Keep session expansion lightweight. Full sanitized JSON is loaded only
		// through the per-request detail endpoint.
		requests[i].RawBody = ""
	}
	common.ApiSuccess(c, gin.H{"session": session, "requests": requests})
}

func GetPromptHistoryRequest(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "prompt request not found"})
		return
	}
	request, err := model.GetPromptRequest(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	refs, blocks, err := model.GetPromptRequestBlocks(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"request": request, "blocks": refs, "content": blocks})
}

func DeletePromptHistorySession(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "invalid prompt session id")
		return
	}
	if err := model.DeletePromptSessions([]int64{id}, 0); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"deleted": 1})
}

func DeletePromptHistoryRequest(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "invalid prompt request id")
		return
	}
	if err := model.DeletePromptRequest(id); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"deleted": 1})
}

func DeletePromptHistory(c *gin.Context) {
	before, _ := strconv.ParseInt(c.Query("before"), 10, 64)
	if before == 0 && c.Query("confirm") != "true" {
		common.ApiErrorMsg(c, "confirm=true is required to clear prompt history")
		return
	}
	if err := model.DeletePromptSessions(nil, before); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"deleted": true})
}
