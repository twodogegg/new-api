package vp

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	taskdto "github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/channel"
	taskcommon "github.com/QuantumNous/new-api/relay/channel/task/taskcommon"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

const (
	defaultBaseURL  = "https://vp.735678.xyz"
	defaultDuration = 4
	maxMediaBytes   = 100 << 20
)

var supportedModels = map[string]struct{}{
	"dreamina-seedance-2-0-mini-hc": {},
	"dreamina-seedance-2-0-fast-hc": {},
	"dreamina-seedance-2-0-hc":      {},
}

type createRequest struct {
	Model         string   `json:"model"`
	Prompt        string   `json:"prompt"`
	Duration      int      `json:"duration"`
	AspectRatio   string   `json:"aspect_ratio,omitempty"`
	Resolution    string   `json:"resolution,omitempty"`
	Images        []string `json:"images,omitempty"`
	Videos        []string `json:"videos,omitempty"`
	Audios        []string `json:"audios,omitempty"`
	GenerateAudio *bool    `json:"generate_audio,omitempty"`
	Watermark     *bool    `json:"watermark,omitempty"`
	Seed          *int     `json:"seed,omitempty"`
}

type responseTask struct {
	ID       string `json:"id"`
	TaskID   string `json:"task_id"`
	Model    string `json:"model"`
	Status   string `json:"status"`
	Progress int    `json:"progress"`
	Error    *struct {
		Message string `json:"message"`
		Code    string `json:"code"`
	} `json:"error"`
	Data *struct {
		ID       string `json:"id"`
		TaskID   string `json:"task_id"`
		Status   string `json:"status"`
		Progress int    `json:"progress"`
		Error    *struct {
			Message string `json:"message"`
			Code    string `json:"code"`
		} `json:"error"`
	} `json:"data"`
}

type uploadResponse struct {
	Data *struct {
		URL string `json:"url"`
	} `json:"data"`
}

type assetResponse struct {
	Data *struct {
		ID     string `json:"Id"`
		IDAlt  string `json:"id"`
		Status string `json:"Status"`
		State  string `json:"status"`
	} `json:"data"`
}

type TaskAdaptor struct {
	taskcommon.BaseBilling
	apiKey  string
	baseURL string
}

func (a *TaskAdaptor) Init(info *relaycommon.RelayInfo) {
	a.apiKey = info.ApiKey
	a.baseURL = normalizeBaseURL(info.ChannelBaseUrl)
}

func (a *TaskAdaptor) ValidateRequestAndSetAction(c *gin.Context, info *relaycommon.RelayInfo) *taskdto.TaskError {
	if taskErr := relaycommon.ValidateMultipartDirect(c, info); taskErr != nil {
		return taskErr
	}
	req, err := relaycommon.GetTaskRequest(c)
	if err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	if _, ok := supportedModels[info.UpstreamModelName]; !ok {
		return service.TaskErrorWrapperLocal(fmt.Errorf("VP does not support model %q", info.UpstreamModelName), "unsupported_model", http.StatusBadRequest)
	}
	duration := req.DurationSeconds()
	if duration != 0 && (duration < 4 || duration > 15) {
		return service.TaskErrorWrapperLocal(fmt.Errorf("VP video duration must be between 4 and 15 seconds"), "invalid_duration", http.StatusBadRequest)
	}
	content := req.VideoContent()
	var images, videos, audios int
	for _, item := range content {
		switch item.Type {
		case "text":
		case "image_url":
			images++
		case "video_url":
			videos++
		case "audio_url":
			audios++
		default:
			return service.TaskErrorWrapperLocal(fmt.Errorf("VP does not support content type %q", item.Type), "invalid_content", http.StatusBadRequest)
		}
	}
	if images > 9 || videos > 3 || audios > 3 {
		return service.TaskErrorWrapperLocal(fmt.Errorf("VP supports at most 9 images, 3 videos, and 3 audios"), "invalid_content", http.StatusBadRequest)
	}
	info.Action = constant.TaskActionGenerate
	c.Set("task_request", req)
	return nil
}

func (a *TaskAdaptor) EstimateBilling(c *gin.Context, _ *relaycommon.RelayInfo) map[string]float64 {
	req, err := relaycommon.GetTaskRequest(c)
	if err != nil {
		return nil
	}
	duration := req.DurationSeconds()
	if duration == 0 {
		duration = defaultDuration
	}
	return map[string]float64{"seconds": float64(duration)}
}

func (a *TaskAdaptor) BuildRequestURL(_ *relaycommon.RelayInfo) (string, error) {
	return a.baseURL + "/v1/videos", nil
}

func (a *TaskAdaptor) BuildRequestHeader(_ *gin.Context, req *http.Request, _ *relaycommon.RelayInfo) error {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	return nil
}

func (a *TaskAdaptor) BuildRequestBody(c *gin.Context, info *relaycommon.RelayInfo) (io.Reader, error) {
	req, err := relaycommon.GetTaskRequest(c)
	if err != nil {
		return nil, err
	}
	body := createRequest{
		Model:         info.UpstreamModelName,
		Prompt:        req.Prompt,
		Duration:      req.DurationSeconds(),
		AspectRatio:   req.AspectRatioValue(),
		Resolution:    req.Resolution,
		GenerateAudio: req.GenerateAudio,
		Watermark:     req.Watermark,
		Seed:          req.Seed,
	}
	if body.Model == "" {
		return nil, fmt.Errorf("upstream model name is empty")
	}
	if body.Duration == 0 {
		body.Duration = defaultDuration
	}
	for _, item := range req.VideoContent() {
		var mediaURL string
		switch item.Type {
		case "text":
			continue
		case "image_url":
			if item.ImageURL != nil {
				mediaURL = item.ImageURL.URL
			}
		case "video_url":
			if item.VideoURL != nil {
				mediaURL = item.VideoURL.URL
			}
		case "audio_url":
			if item.AudioURL != nil {
				mediaURL = item.AudioURL.URL
			}
		}
		asset, err := a.registerAsset(c.Request.Context(), mediaURL, item.Type)
		if err != nil {
			return nil, err
		}
		switch item.Type {
		case "image_url":
			body.Images = append(body.Images, asset)
		case "video_url":
			body.Videos = append(body.Videos, asset)
		case "audio_url":
			body.Audios = append(body.Audios, asset)
		}
	}
	data, err := common.Marshal(body)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(data), nil
}

func (a *TaskAdaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, requestBody io.Reader) (*http.Response, error) {
	return channel.DoTaskApiRequest(a, c, info, requestBody)
}

func (a *TaskAdaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (string, []byte, *taskdto.TaskError) {
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", nil, service.TaskErrorWrapper(err, "read_response_body_failed", http.StatusInternalServerError)
	}
	_ = resp.Body.Close()
	var upstream responseTask
	if err := common.Unmarshal(responseBody, &upstream); err != nil {
		return "", nil, service.TaskErrorWrapper(err, "unmarshal_response_body_failed", http.StatusBadGateway)
	}
	upstreamID := upstream.ID
	if upstreamID == "" {
		upstreamID = upstream.TaskID
	}
	if upstreamID == "" && upstream.Data != nil {
		upstreamID = upstream.Data.ID
		if upstreamID == "" {
			upstreamID = upstream.Data.TaskID
		}
	}
	if upstreamID == "" {
		return "", nil, service.TaskErrorWrapperLocal(fmt.Errorf("VP upstream task id is empty"), "invalid_response", http.StatusBadGateway)
	}
	video := dto.NewOpenAIVideo()
	video.ID = info.PublicTaskID
	video.TaskID = info.PublicTaskID
	video.Model = info.OriginModelName
	video.CreatedAt = time.Now().Unix()
	if req, err := relaycommon.GetTaskRequest(c); err == nil {
		video.Duration = req.DurationSeconds()
		if video.Duration == 0 {
			video.Duration = defaultDuration
		}
		video.Seconds = strconv.Itoa(video.Duration)
		video.AspectRatio = req.AspectRatioValue()
		video.Resolution = req.Resolution
	}
	c.JSON(http.StatusOK, video)
	return upstreamID, responseBody, nil
}

func (a *TaskAdaptor) FetchTask(baseURL, key string, body map[string]any, proxy string) (*http.Response, error) {
	taskID, ok := body["task_id"].(string)
	if !ok || taskID == "" {
		return nil, fmt.Errorf("invalid task_id")
	}
	req, err := http.NewRequest(http.MethodGet, normalizeBaseURL(baseURL)+"/v1/videos/"+url.PathEscape(taskID), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	client, err := service.GetHttpClientWithProxy(proxy)
	if err != nil {
		return nil, fmt.Errorf("new proxy http client failed: %w", err)
	}
	return client.Do(req)
}

func (a *TaskAdaptor) ParseTaskResult(respBody []byte) (*relaycommon.TaskInfo, error) {
	var response responseTask
	if err := common.Unmarshal(respBody, &response); err != nil {
		return nil, fmt.Errorf("unmarshal VP task result failed: %w", err)
	}
	status := response.Status
	progress := response.Progress
	errInfo := response.Error
	if response.Data != nil {
		if status == "" {
			status = response.Data.Status
		}
		if progress == 0 {
			progress = response.Data.Progress
		}
		if errInfo == nil {
			errInfo = response.Data.Error
		}
	}
	result := &relaycommon.TaskInfo{TaskID: response.ID}
	switch strings.ToLower(status) {
	case "queued", "pending":
		result.Status = model.TaskStatusQueued
		result.Progress = taskcommon.ProgressQueued
	case "processing", "running", "in_progress":
		result.Status = model.TaskStatusInProgress
		result.Progress = fmt.Sprintf("%d%%", progress)
		if progress <= 0 || progress >= 100 {
			result.Progress = taskcommon.ProgressInProgress
		}
	case "completed", "succeeded", "success":
		result.Status = model.TaskStatusSuccess
		result.Progress = taskcommon.ProgressComplete
	case "failed", "failure", "error", "expired", "cancelled", "canceled":
		result.Status = model.TaskStatusFailure
		result.Progress = taskcommon.ProgressComplete
		result.Reason = "video generation failed"
		if errInfo != nil && errInfo.Message != "" {
			result.Reason = errInfo.Message
		}
	default:
		return nil, fmt.Errorf("unknown VP task status %q", status)
	}
	return result, nil
}

func (a *TaskAdaptor) ConvertToOpenAIVideo(task *model.Task) ([]byte, error) {
	video := task.ToOpenAIVideo()
	if task.PrivateData.VideoRequest != nil {
		video.Duration = task.PrivateData.VideoRequest.Duration
		video.AspectRatio = task.PrivateData.VideoRequest.AspectRatio
		video.Resolution = task.PrivateData.VideoRequest.Resolution
	}
	if video.Duration == 0 && task.PrivateData.BillingContext != nil {
		video.Duration = int(task.PrivateData.BillingContext.OtherRatios["seconds"])
	}
	if video.Duration > 0 {
		video.Seconds = strconv.Itoa(video.Duration)
	}
	if task.Status == model.TaskStatusSuccess {
		video.VideoURL = taskcommon.BuildProxyURL(task.TaskID)
		video.SetMetadata("url", video.VideoURL)
	}
	return common.Marshal(video)
}

func (a *TaskAdaptor) GetModelList() []string {
	return []string{
		"dreamina-seedance-2-0-mini-hc",
		"dreamina-seedance-2-0-fast-hc",
		"dreamina-seedance-2-0-hc",
	}
}

func (a *TaskAdaptor) GetChannelName() string {
	return "VP"
}

func (a *TaskAdaptor) registerAsset(ctx context.Context, mediaURL, contentType string) (string, error) {
	if strings.HasPrefix(mediaURL, "asset://") {
		return mediaURL, nil
	}
	data, filename, _, err := fetchMedia(ctx, mediaURL, contentType)
	if err != nil {
		return "", err
	}
	kind, assetType := mediaKind(contentType)
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	if err := writer.WriteField("kind", kind); err != nil {
		return "", err
	}
	if err := writer.WriteField("purpose", "video-reference"); err != nil {
		return "", err
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(data); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}
	uploadRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/pg/assets", &form)
	if err != nil {
		return "", err
	}
	uploadRequest.Header.Set("Authorization", "Bearer "+a.apiKey)
	uploadRequest.Header.Set("Content-Type", writer.FormDataContentType())
	uploadRequest.Header.Set("User-Agent", "NewAPI/VP")
	var uploaded uploadResponse
	if err := a.doJSON(uploadRequest, &uploaded); err != nil {
		return "", fmt.Errorf("VP upload asset failed: %w", err)
	}
	if uploaded.Data == nil || strings.TrimSpace(uploaded.Data.URL) == "" {
		return "", fmt.Errorf("VP upload asset returned no URL")
	}
	registeredRequest, err := a.newJSONRequest(ctx, http.MethodPost, "/v1/sd/assets", map[string]string{
		"URL": uploaded.Data.URL, "Name": filename, "AssetType": assetType,
	})
	if err != nil {
		return "", err
	}
	var registered assetResponse
	if err := a.doJSON(registeredRequest, &registered); err != nil {
		return "", fmt.Errorf("VP register asset failed: %w", err)
	}
	if registered.Data == nil {
		return "", fmt.Errorf("VP register asset returned no ID")
	}
	assetID := registered.Data.ID
	if assetID == "" {
		assetID = registered.Data.IDAlt
	}
	if assetID == "" {
		return "", fmt.Errorf("VP register asset returned no ID")
	}
	for range 60 {
		statusRequest, err := a.newJSONRequest(ctx, http.MethodGet, "/v1/sd/assets/"+url.PathEscape(assetID), nil)
		if err != nil {
			return "", err
		}
		var asset assetResponse
		if err := a.doJSON(statusRequest, &asset); err != nil {
			return "", fmt.Errorf("VP query asset failed: %w", err)
		}
		status := ""
		if asset.Data != nil {
			status = asset.Data.Status
			if status == "" {
				status = asset.Data.State
			}
		}
		switch strings.ToLower(status) {
		case "active":
			return "asset://" + assetID, nil
		case "failed", "downloadfailed":
			return "", fmt.Errorf("VP asset processing failed")
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return "", fmt.Errorf("VP asset processing timed out")
}

func (a *TaskAdaptor) newJSONRequest(ctx context.Context, method, endpoint string, payload any) (*http.Request, error) {
	var body io.Reader
	if payload != nil {
		data, err := common.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.baseURL+endpoint, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	req.Header.Set("User-Agent", "NewAPI/VP")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

func (a *TaskAdaptor) doJSON(req *http.Request, target any) error {
	response, err := service.GetHttpClient().Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if err != nil {
		return err
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("status %d: %s", response.StatusCode, relaycommon.SanitizeLogText(string(body)))
	}
	if err := common.Unmarshal(body, target); err != nil {
		return err
	}
	return nil
}

func fetchMedia(ctx context.Context, mediaURL, contentType string) ([]byte, string, string, error) {
	if strings.TrimSpace(mediaURL) == "" {
		return nil, "", "", fmt.Errorf("%s URL is required", contentType)
	}
	if strings.HasPrefix(mediaURL, "data:") {
		return decodeDataURL(mediaURL, contentType)
	}
	if err := service.ValidateSSRFProtectedFetchURL(mediaURL); err != nil {
		return nil, "", "", fmt.Errorf("media URL rejected: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mediaURL, nil)
	if err != nil {
		return nil, "", "", err
	}
	response, err := service.GetSSRFProtectedHTTPClient().Do(req)
	if err != nil {
		return nil, "", "", err
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, "", "", fmt.Errorf("media download returned status %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxMediaBytes+1))
	if err != nil {
		return nil, "", "", err
	}
	if len(data) > maxMediaBytes {
		return nil, "", "", fmt.Errorf("media file exceeds 100 MiB")
	}
	parsedURL, _ := url.Parse(mediaURL)
	filename := path.Base(parsedURL.Path)
	return normalizeMedia(data, filename, response.Header.Get("Content-Type"), contentType)
}

func decodeDataURL(value, contentType string) ([]byte, string, string, error) {
	header, encoded, ok := strings.Cut(value, ",")
	if !ok || !strings.HasPrefix(header, "data:") || !strings.HasSuffix(header, ";base64") {
		return nil, "", "", fmt.Errorf("invalid data URL")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, "", "", fmt.Errorf("invalid data URL: %w", err)
	}
	if len(data) > maxMediaBytes {
		return nil, "", "", fmt.Errorf("media file exceeds 100 MiB")
	}
	return normalizeMedia(data, "reference", strings.TrimSuffix(strings.TrimPrefix(header, "data:"), ";base64"), contentType)
}

func normalizeMedia(data []byte, filename, contentType, expectedType string) ([]byte, string, string, error) {
	mediaType, _, _ := mime.ParseMediaType(contentType)
	if mediaType == "" || mediaType == "application/octet-stream" {
		mediaType = http.DetectContentType(data)
	}
	expectedKind, _ := mediaKind(expectedType)
	valid := (expectedKind == "image" && strings.HasPrefix(mediaType, "image/")) ||
		(expectedKind == "video" && strings.HasPrefix(mediaType, "video/")) ||
		(expectedKind == "audio" && (strings.HasPrefix(mediaType, "audio/") || mediaType == "application/ogg"))
	if !valid {
		return nil, "", "", fmt.Errorf("media MIME type %q does not match %s", mediaType, expectedKind)
	}
	filename = strings.TrimSpace(filename)
	if filename == "" || filename == "." || filename == "/" {
		filename = "reference"
	}
	if path.Ext(filename) == "" {
		if extensions, _ := mime.ExtensionsByType(mediaType); len(extensions) > 0 {
			filename += extensions[0]
		}
	}
	return data, filename, mediaType, nil
}

func mediaKind(contentType string) (string, string) {
	switch contentType {
	case "image_url":
		return "image", "Image"
	case "video_url":
		return "video", "Video"
	case "audio_url":
		return "audio", "Audio"
	default:
		return "", ""
	}
}

func normalizeBaseURL(baseURL string) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return defaultBaseURL
	}
	return baseURL
}
