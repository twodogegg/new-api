package relay

import (
	"context"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const imageLogResponseBodyKey = "image_log_response_body"

// RecordImageLog stores a successful OpenAI-compatible image response. The
// response body is supplied explicitly so task-plugin image endpoints can use
// the same persistence path as ordinary relay requests.
func RecordImageLog(c *gin.Context, info *relaycommon.RelayInfo, request any, responseBody, operation string, quota int) {
	if c == nil || info == nil || request == nil {
		return
	}
	if !common.GetEnvOrDefaultBool("IMAGE_LOG_ENABLED", true) {
		return
	}
	if strings.TrimSpace(responseBody) == "" {
		return
	}
	if model.DB == nil {
		logger.LogWarn(c, common.LogText("image log storage is unavailable"))
		return
	}
	requestBody, err := common.Marshal(request)
	if err != nil {
		logger.LogError(c, "failed to marshal image log request: "+err.Error())
		return
	}
	useTime := int(time.Since(info.StartTime).Seconds())
	images := extractImageLogOutputs(responseBody, gjson.GetBytes(requestBody, "output_format").String())
	content := ""
	if len(images) == 0 {
		content = "upstream returned no image output"
	}
	// Persist metadata before archival so a slow or failed COS upload cannot
	// hide a successful generation. Image bytes never enter the database.
	log := &model.ImageLog{
		UserId:            info.UserId,
		TokenId:           info.TokenId,
		ChannelId:         info.GetChannelID(),
		Username:          c.GetString("username"),
		TokenName:         c.GetString("token_name"),
		ModelName:         info.OriginModelName,
		Operation:         operation,
		Prompt:            gjson.GetBytes(requestBody, "prompt").String(),
		RequestId:         c.GetString(common.RequestIdKey),
		UpstreamRequestId: c.GetString(common.UpstreamRequestIdKey),
		RequestBody:       common.RedactBase64ImagePayloads(string(requestBody)),
		ResponseBody:      common.RedactBase64ImagePayloads(responseBody),
		Images:            "[]",
		ReferenceImages:   "[]",
		Status:            "success",
		ErrorMessage:      content,
		Quota:             quota,
		UseTime:           useTime,
	}
	if err := model.RecordImageLog(log); err != nil {
		logger.LogError(c, "failed to record image log: "+err.Error())
		return
	}
	if !system_setting.GetCOSStorageSetting().Enabled {
		return
	}
	storage, err := service.NewCOSStorage()
	if err != nil {
		logger.LogWarn(c, common.LogText("failed to initialize COS image-log storage: %s", common.MaskSensitiveInfo(err.Error())))
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 2*time.Minute)
	defer cancel()
	images = uploadImageLogSources(ctx, c, storage, images)
	referenceImages := uploadImageLogReferences(ctx, c, storage, requestBody)
	if err := log.UpdateImageSources(images, referenceImages); err != nil {
		logger.LogWarn(c, common.LogText("failed to save COS image-log sources: %s", err.Error()))
	}
}

func extractImageLogOutputs(responseBody, format string) []string {
	if format == "" {
		format = "png"
	}
	var urls, encoded []string
	for _, item := range gjson.Get(responseBody, "data").Array() {
		if b64 := item.Get("b64_json").String(); b64 != "" {
			outputFormat := item.Get("output_format").String()
			if outputFormat == "" {
				outputFormat = format
			}
			encoded = append(encoded, "data:image/"+outputFormat+";base64,"+b64)
		}
		if url := item.Get("url").String(); url != "" {
			urls = append(urls, url)
		}
	}
	// Some compatible providers split one image's URL and base64 into separate
	// entries. Match the relay's image-count semantics and archive it once.
	images := make([]string, 0, max(len(urls), len(encoded)))
	for i := range max(len(urls), len(encoded)) {
		if i < len(encoded) {
			images = append(images, encoded[i])
		} else {
			images = append(images, urls[i])
		}
	}
	return images
}

func uploadImageLogSources(ctx context.Context, c *gin.Context, storage *service.COSStorage, images []string) []string {
	stored := make([]string, 0, len(images))
	for _, source := range images {
		objectKey, err := storage.UploadImage(ctx, source)
		if err != nil {
			logger.LogWarn(c, common.LogText("failed to upload image-log media to COS: %s", common.MaskSensitiveInfo(err.Error())))
			continue
		}
		stored = append(stored, service.COSObjectKeyReferencePrefix+objectKey)
	}
	return stored
}

func uploadImageLogReferences(ctx context.Context, c *gin.Context, storage *service.COSStorage, request []byte) []string {
	images := uploadImageLogSources(ctx, c, storage, extractReferenceImageValues(request))
	contentType := c.GetHeader("Content-Type")
	if original, exists := c.Get("_original_multipart_ct"); exists {
		contentType, _ = original.(string)
	}
	if !strings.HasPrefix(strings.ToLower(contentType), "multipart/form-data") {
		return images
	}
	form, err := common.ParseMultipartFormReusable(c)
	if err != nil {
		logger.LogWarn(c, "failed to read image log reference files: "+err.Error())
		return images
	}
	defer form.RemoveAll()
	for _, fileHeaders := range form.File {
		for _, header := range fileHeaders {
			file, err := header.Open()
			if err != nil {
				logger.LogWarn(c, common.LogText("failed to open image-log reference: %s", err.Error()))
				continue
			}
			objectKey, uploadErr := storage.UploadMediaContent(ctx, file, header.Header.Get("Content-Type"), "image")
			file.Close()
			if uploadErr != nil {
				logger.LogWarn(c, common.LogText("failed to upload image-log reference to COS: %s", common.MaskSensitiveInfo(uploadErr.Error())))
				continue
			}
			images = append(images, service.COSObjectKeyReferencePrefix+objectKey)
		}
	}
	return images
}

func extractReferenceImageValues(request []byte) []string {
	images := make([]string, 0)
	for _, key := range []string{"images", "image", "image[]"} {
		result := gjson.GetBytes(request, key)
		if result.Type == gjson.String && result.String() != "" {
			images = append(images, result.String())
			continue
		}
		for _, value := range result.Array() {
			if value.Type == gjson.String && value.String() != "" {
				images = append(images, value.String())
			}
		}
	}
	return images
}
