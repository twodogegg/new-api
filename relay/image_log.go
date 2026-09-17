package relay

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const imageLogResponseBodyKey = "image_log_response_body"

func recordImageLog(c *gin.Context, info *relaycommon.RelayInfo, request *dto.ImageRequest, operation string) {
	if c == nil || info == nil || request == nil {
		return
	}
	if !common.GetEnvOrDefaultBool("IMAGE_LOG_ENABLED", true) {
		return
	}
	requestBody, err := common.Marshal(request)
	if err != nil {
		logger.LogError(c, "failed to marshal image log request: "+err.Error())
		return
	}
	referenceImages := extractReferenceImages(c, request)
	referenceImagesBody, err := common.Marshal(referenceImages)
	if err != nil {
		logger.LogError(c, "failed to marshal image log reference images: "+err.Error())
		return
	}
	responseBody := c.GetString(imageLogResponseBodyKey)
	images := make([]string, 0)
	for _, item := range gjson.Get(responseBody, "data").Array() {
		if url := item.Get("url").String(); url != "" {
			images = append(images, url)
			continue
		}
		if b64 := item.Get("b64_json").String(); b64 != "" {
			images = append(images, "data:image/png;base64,"+b64)
		}
	}
	imagesBody, err := common.Marshal(images)
	if err != nil {
		logger.LogError(c, "failed to marshal image log outputs: "+err.Error())
		return
	}
	content := ""
	if len(images) == 0 {
		content = "upstream returned no image output"
	}
	// RequestBody and ResponseBody keep the surrounding JSON structure but
	// with embedded base64 blobs replaced by placeholders. The full image
	// bytes live exactly once in Images / ReferenceImages, which back the
	// per-image endpoint; storing them again here would triple row size.
	if err := model.RecordImageLog(&model.ImageLog{
		UserId:              info.UserId,
		TokenId:             info.TokenId,
		ChannelId:           info.ChannelId,
		Username:            c.GetString("username"),
		TokenName:           c.GetString("token_name"),
		ModelName:           info.OriginModelName,
		Operation:           operation,
		Prompt:              request.Prompt,
		RequestId:           c.GetString(common.RequestIdKey),
		UpstreamRequestId:   c.GetString(common.UpstreamRequestIdKey),
		RequestBody:         common.RedactBase64ImagePayloads(string(requestBody)),
		ResponseBody:        common.RedactBase64ImagePayloads(responseBody),
		Images:              string(imagesBody),
		ReferenceImages:     string(referenceImagesBody),
		ImageCount:          len(images),
		ReferenceImageCount: len(referenceImages),
		Status:              "success",
		ErrorMessage:        content,
		UseTime:             int(time.Since(info.StartTime).Seconds()),
	}); err != nil {
		logger.LogError(c, "failed to record image log: "+err.Error())
	}
}

func extractReferenceImages(c *gin.Context, request *dto.ImageRequest) []string {
	images := extractReferenceImageValues(request)
	if c == nil {
		return images
	}
	form, err := common.ParseMultipartFormReusable(c)
	if err != nil {
		logger.LogWarn(c, "failed to read image log reference files: "+err.Error())
		return images
	}
	for _, fileHeaders := range form.File {
		for _, header := range fileHeaders {
			if image := encodeMultipartImage(header); image != "" {
				images = append(images, image)
			}
		}
	}
	return images
}

func extractReferenceImageValues(request *dto.ImageRequest) []string {
	if request == nil {
		return nil
	}
	images := make([]string, 0)
	for _, raw := range []json.RawMessage{request.Images, request.Image} {
		if len(raw) == 0 || string(raw) == "null" {
			continue
		}
		var values []string
		if err := common.Unmarshal(raw, &values); err == nil {
			images = append(images, values...)
			continue
		}
		var value string
		if err := common.Unmarshal(raw, &value); err == nil && value != "" {
			images = append(images, value)
		}
	}
	return images
}

func encodeMultipartImage(header *multipart.FileHeader) string {
	if header == nil || header.Size <= 0 || header.Size > 20<<20 {
		return ""
	}
	file, err := header.Open()
	if err != nil {
		return ""
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 20<<20+1))
	if err != nil || len(data) == 0 || len(data) > 20<<20 {
		return ""
	}
	contentType := http.DetectContentType(data)
	if len(contentType) < 6 || contentType[:6] != "image/" {
		return ""
	}
	return "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(data)
}
