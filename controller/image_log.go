package controller

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"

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
	log, ok := loadImageLogForViewer(c)
	if !ok {
		return
	}
	// Media is served per-image via GetImageLogImage. Keep source lists out of
	// the detail response, including base64 blobs in historical records.
	log.Images = ""
	log.ReferenceImages = ""
	log.RequestBody = common.RedactBase64ImagePayloads(log.RequestBody)
	log.ResponseBody = common.RedactBase64ImagePayloads(log.ResponseBody)
	common.ApiSuccess(c, log)
}

func GetImageLogImage(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "invalid image log id"})
		return
	}
	kind := c.Param("kind")
	if kind != "output" && kind != "reference" {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "invalid image kind"})
		return
	}
	index, err := strconv.Atoi(c.Param("index"))
	if err != nil || index < 0 {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "invalid image index"})
		return
	}
	var userID *int
	if c.GetInt("role") < common.RoleAdminUser {
		currentUserID := c.GetInt("id")
		userID = &currentUserID
	}
	source, exists, err := model.GetImageLogImage(userID, id, kind, index)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "image log not found"})
		return
	}
	source, err = service.ResolveStoredMediaURL(c.Request.Context(), source)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "message": "failed to fetch image"})
		return
	}
	// Log payloads are immutable, so the browser can cache the resolved image.
	// Every response is raw image bytes: stored data URLs are decoded locally
	// and http(s) URLs are proxied server-side, because the dashboard session
	// travels in an Authorization header that <img> tags cannot carry.
	c.Header("Cache-Control", "private, max-age=86400")
	if mediaType, payload, ok := parseImageDataUrl(source); ok {
		data, err := decodeBase64ImagePayload(payload)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "image data is corrupted"})
			return
		}
		c.Data(http.StatusOK, mediaType, data)
		return
	}
	if strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") {
		proxyStoredImageUrl(c, source)
		return
	}
	c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "image not found"})
}

// imageProxyMaxBytes bounds how much of a proxied upstream image is forwarded;
// log images are generation outputs, so anything beyond this is pathological.
const imageProxyMaxBytes = 64 << 20

// proxyStoredImageUrl streams an image from a stored upstream URL. The bytes
// are fetched server-side so the browser only ever talks to this origin.
func proxyStoredImageUrl(c *gin.Context, rawURL string) {
	if err := service.ValidateSSRFProtectedFetchURL(rawURL); err != nil {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "message": fmt.Sprintf("image url blocked: %v", err)})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "message": "failed to build image request"})
		return
	}
	resp, err := service.GetSSRFProtectedHTTPClient().Do(req)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "message": "failed to fetch image"})
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "message": fmt.Sprintf("upstream returned status %d", resp.StatusCode)})
		return
	}
	if contentType := resp.Header.Get("Content-Type"); contentType != "" {
		c.Header("Content-Type", contentType)
	}
	c.Status(http.StatusOK)
	if _, err := io.Copy(c.Writer, io.LimitReader(resp.Body, imageProxyMaxBytes)); err != nil {
		logger.LogError(c.Request.Context(), "failed to stream image log content: "+err.Error())
	}
}

// decodeBase64ImagePayload decodes standard base64, tolerating the unpadded
// variant some upstreams return inside b64_json fields.
func decodeBase64ImagePayload(payload string) ([]byte, error) {
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return base64.RawStdEncoding.DecodeString(payload)
	}
	return data, nil
}

// parseImageDataUrl splits a stored "data:<media type>;base64,<payload>" URL.
func parseImageDataUrl(source string) (string, string, bool) {
	if !strings.HasPrefix(source, "data:") {
		return "", "", false
	}
	marker := ";base64,"
	separator := strings.Index(source, marker)
	if separator < 0 {
		return "", "", false
	}
	mediaType := source[len("data:"):separator]
	payload := source[separator+len(marker):]
	if mediaType == "" || payload == "" {
		return "", "", false
	}
	return mediaType, payload, true
}

func loadImageLogForViewer(c *gin.Context) (*model.ImageLog, bool) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "invalid image log id")
		return nil, false
	}
	var userID *int
	if c.GetInt("role") < common.RoleAdminUser {
		currentUserID := c.GetInt("id")
		userID = &currentUserID
	}
	log, exists, err := model.GetImageLog(userID, id)
	if err != nil {
		common.ApiError(c, err)
		return nil, false
	}
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "image log not found"})
		return nil, false
	}
	return log, true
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
