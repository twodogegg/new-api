package controller

import (
	"net/http"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

func GetAllImageLogs(c *gin.Context) {
	writeImageLogs(c, nil)
}

func GetUserImageLogs(c *gin.Context) {
	userID := c.GetInt("id")
	writeImageLogs(c, &userID)
}

func GetImageLogDetail(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "invalid image log id")
		return
	}
	var userID *int
	if c.GetInt("role") < common.RoleAdminUser {
		currentUserID := c.GetInt("id")
		userID = &currentUserID
	}
	log, exists, err := model.GetImageLog(userID, id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "image log not found"})
		return
	}
	common.ApiSuccess(c, log)
}

func writeImageLogs(c *gin.Context, userID *int) {
	pageInfo := common.GetPageQuery(c)
	startTimestamp, _ := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	endTimestamp, _ := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	channelID, _ := strconv.Atoi(c.Query("channel_id"))
	items, total, err := model.GetImageLogs(userID, pageInfo.GetStartIdx(), pageInfo.GetPageSize(), model.ImageLogQueryParams{
		ModelName:         c.Query("model_name"),
		Operation:         c.Query("operation"),
		Status:            c.Query("status"),
		Prompt:            c.Query("prompt"),
		RequestID:         c.Query("request_id"),
		UpstreamRequestID: c.Query("upstream_request_id"),
		ChannelID:         channelID,
		StartTimestamp:    startTimestamp, EndTimestamp: endTimestamp,
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(items)
	common.ApiSuccess(c, pageInfo)
}
