package hailuov2

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	taskdto "github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/channel"
	"github.com/QuantumNous/new-api/relay/channel/task/taskcommon"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

const (
	ModelName                = constant.MiniMaxH3ModelName
	GoldfishModelName        = constant.MiniMaxH3GoldfishModelName
	SingularityModelName     = constant.MiniMaxH3SingularityModelName
	extraImagePrice          = 0.04
	freeInputImages          = 5
	maxReferenceInputSeconds = 15
)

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
	if info.Action == constant.TaskActionSecondSampling {
		if info.OriginTaskID == "" {
			return service.TaskErrorWrapperLocal(fmt.Errorf("origin task is required"), "task_not_exist", http.StatusBadRequest)
		}
		return nil
	}
	if info.Action == constant.TaskActionContinuation {
		if info.OriginTaskID == "" {
			return service.TaskErrorWrapperLocal(fmt.Errorf("origin task is required"), "task_not_exist", http.StatusBadRequest)
		}
		return nil
	}
	if taskErr := relaycommon.ValidateVolcengineVideoRequest(c, info); taskErr != nil {
		return taskErr
	}
	// H3 evolves independently from this gateway. Keep only the shared request
	// shape and billing checks above; model capabilities and parameters belong
	// to the upstream service.
	info.Action = constant.TaskActionGenerate
	return nil
}

func (a *TaskAdaptor) BuildRequestURL(info *relaycommon.RelayInfo) (string, error) {
	if a.baseURL == "" {
		return "", fmt.Errorf("local H3 upstream base URL is required")
	}
	if info.Action == constant.TaskActionContinuation && info.OriginTaskID != "" {
		return a.baseURL + "/v2/video_generation/" + url.PathEscape(info.OriginTaskID) + "/continue", nil
	}
	// 二采沿用首遍任务的 latent，必须调用同一任务的专用 endpoint。
	// 由 relay info 注入 origin task id，普通生成仍走 /v2/video_generation。
	if info.Action == constant.TaskActionSecondSampling && info.OriginTaskID != "" {
		return a.baseURL + "/v2/video_generation/" + url.PathEscape(info.OriginTaskID) + "/second-sampling", nil
	}
	return a.baseURL + "/v2/video_generation", nil
}

func (a *TaskAdaptor) BuildRequestHeader(_ *gin.Context, req *http.Request, _ *relaycommon.RelayInfo) error {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	return nil
}

func requestBodyWithChannelOverride(data []byte, info *relaycommon.RelayInfo) (io.Reader, error) {
	if info.ChannelMeta != nil && len(info.ParamOverride) > 0 {
		var err error
		data, err = relaycommon.ApplyParamOverrideWithRelayInfo(data, info)
		if err != nil {
			return nil, err
		}
	}
	return bytes.NewReader(data), nil
}

func (a *TaskAdaptor) BuildRequestBody(c *gin.Context, info *relaycommon.RelayInfo) (io.Reader, error) {
	if info.Action == constant.TaskActionSecondSampling {
		value, exists := c.Get("second_sampling_request")
		if !exists {
			return nil, fmt.Errorf("second sampling parameters are missing")
		}
		request := struct {
			TargetResolution string  `json:"target_resolution"`
			DITSteps         int     `json:"dit_steps"`
			Scale            float64 `json:"scale"`
			Redraw           string  `json:"redraw"`
			Front            bool    `json:"front,omitempty"`
		}{}
		valueData, err := common.Marshal(value)
		if err != nil {
			return nil, err
		}
		if err := common.Unmarshal(valueData, &request); err != nil {
			return nil, err
		}
		data, err := common.Marshal(request)
		if err != nil {
			return nil, err
		}
		return requestBodyWithChannelOverride(data, info)
	}
	if info.Action == constant.TaskActionContinuation {
		value, exists := c.Get("continuation_request")
		if !exists {
			return nil, fmt.Errorf("continuation parameters are missing")
		}
		data, err := common.Marshal(value)
		if err != nil {
			return nil, err
		}
		return requestBodyWithChannelOverride(data, info)
	}
	var request map[string]any
	if err := common.UnmarshalBodyReusable(c, &request); err != nil {
		return nil, err
	}
	request["model"] = info.UpstreamModelName
	data, err := common.Marshal(request)
	if err != nil {
		return nil, err
	}
	return requestBodyWithChannelOverride(data, info)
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

	var createResponse CreateResponse
	if err := common.Unmarshal(responseBody, &createResponse); err != nil {
		return "", nil, service.TaskErrorWrapper(err, "unmarshal_response_body_failed", http.StatusInternalServerError)
	}
	if createResponse.TaskID == "" {
		return "", nil, service.TaskErrorWrapperLocal(fmt.Errorf("upstream task_id is empty"), "invalid_response", http.StatusBadGateway)
	}

	video := dto.NewVolcengineVideoTask()
	video.ID = info.PublicTaskID
	c.JSON(http.StatusOK, video)
	return createResponse.TaskID, responseBody, nil
}

func (a *TaskAdaptor) FetchTask(baseURL, key string, body map[string]any, proxy string) (*http.Response, error) {
	taskID, ok := body["task_id"].(string)
	if !ok || taskID == "" {
		return nil, fmt.Errorf("invalid task_id")
	}
	requestURL := normalizeBaseURL(baseURL) + "/v2/query/video_generation/" + url.PathEscape(taskID)
	req, err := http.NewRequest(http.MethodGet, requestURL, nil)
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

func (a *TaskAdaptor) CancelTask(baseURL, key string, taskID string, proxy string) (*http.Response, error) {
	if strings.TrimSpace(taskID) == "" {
		return nil, fmt.Errorf("invalid task_id")
	}

	req, err := http.NewRequest(
		http.MethodDelete,
		normalizeBaseURL(baseURL)+"/v2/video_generation/"+url.PathEscape(taskID),
		nil,
	)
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
	var response QueryResponse
	if err := common.Unmarshal(respBody, &response); err != nil {
		return nil, fmt.Errorf("unmarshal task result failed: %w", err)
	}
	if response.Task.Status == "" {
		var errorResponse ErrorResponse
		if err := common.Unmarshal(respBody, &errorResponse); err == nil && errorResponse.Error.Message != "" {
			return nil, fmt.Errorf("minimax query failed (%s): %s", errorResponse.Error.HTTPCode, errorResponse.Error.Message)
		}
		return nil, fmt.Errorf("minimax query returned empty task status")
	}
	result := &relaycommon.TaskInfo{TaskID: response.Task.ID}
	switch response.Task.Status {
	case "queued":
		result.Status = model.TaskStatusQueued
		result.Progress = taskcommon.ProgressQueued
		if response.Task.Progress != nil && response.Task.Progress.Percent != nil && *response.Task.Progress.Percent >= 0 && *response.Task.Progress.Percent < 100 {
			result.Progress = fmt.Sprintf("%d%%", *response.Task.Progress.Percent)
		}
	case "processing", "running", "initializing", "sampling", "decoding":
		result.Status = model.TaskStatusInProgress
		result.Progress = taskcommon.ProgressInProgress
		if response.Task.Progress != nil && response.Task.Progress.Percent != nil && *response.Task.Progress.Percent >= 0 && *response.Task.Progress.Percent < 100 {
			result.Progress = fmt.Sprintf("%d%%", *response.Task.Progress.Percent)
		}
	case "succeeded":
		result.Status = model.TaskStatusSuccess
		result.Progress = taskcommon.ProgressComplete
		result.Url = response.Task.Content.URL
	case "failed", "cancelled", "expired":
		result.Status = model.TaskStatusFailure
		result.Progress = taskcommon.ProgressComplete
		result.Reason = response.Task.Status
		if response.Task.Error != nil {
			result.Code, _ = strconv.Atoi(response.Task.Error.Code)
			result.Reason = response.Task.Error.Message
		}
	}
	return result, nil
}

func (a *TaskAdaptor) GetModelList() []string {
	return []string{ModelName, GoldfishModelName, SingularityModelName}
}

func (a *TaskAdaptor) GetChannelName() string {
	return "minimax-video-v2"
}

func (a *TaskAdaptor) ConvertToOpenAIVideo(task *model.Task) ([]byte, error) {
	video := dto.NewVolcengineVideoTask()
	video.ID = task.TaskID
	video.SetStatus(string(task.Status))
	video.Progress = task.Progress
	var response QueryResponse
	if err := common.Unmarshal(task.Data, &response); err != nil {
		return nil, fmt.Errorf("unmarshal task data failed: %w", err)
	}
	if task.Status == model.TaskStatusSuccess {
		video.SetVideoURL(taskcommon.BuildProxyURL(task.TaskID))
	}
	if response.Task.Error != nil {
		video.Error = &dto.VolcengineVideoError{
			Code:    response.Task.Error.Code,
			Message: response.Task.Error.Message,
		}
	}
	return common.Marshal(video)
}

func (a *TaskAdaptor) EstimateBilling(c *gin.Context, info *relaycommon.RelayInfo) map[string]float64 {
	req, err := relaycommon.GetTaskRequest(c)
	if err != nil || info.PriceData.ModelPrice <= 0 {
		return nil
	}

	inputImages := 0
	hasReferenceVideo := false
	for _, item := range req.Content {
		if item.Type == "image_url" {
			inputImages++
		}
		if item.Type == "video_url" && item.Role == "reference_video" {
			hasReferenceVideo = true
		}
	}
	billableSeconds := req.DurationSeconds()
	if hasReferenceVideo {
		billableSeconds += maxReferenceInputSeconds
	}
	estimatedCost := info.PriceData.ModelPrice * float64(billableSeconds)
	if inputImages > freeInputImages {
		estimatedCost += extraImagePrice * float64(inputImages-freeInputImages)
	}
	return map[string]float64{"billable_units": estimatedCost / info.PriceData.ModelPrice}
}

func (a *TaskAdaptor) AdjustBillingOnCompleteChecked(task *model.Task, _ *relaycommon.TaskInfo) (int, *common.QuotaClamp) {
	if task == nil || task.PrivateData.BillingContext == nil {
		return 0, nil
	}
	var response QueryResponse
	if err := common.Unmarshal(task.Data, &response); err != nil {
		logger.LogWarn(context.Background(), fmt.Sprintf("local H3 task %s keeps its pre-consumed quota because completion usage could not be decoded: %v", task.TaskID, err))
		return 0, nil
	}
	if response.Task.Usage.TotalSeconds <= 0 {
		logger.LogWarn(context.Background(), fmt.Sprintf("local H3 task %s keeps its pre-consumed quota because completion usage is unavailable", task.TaskID))
		return 0, nil
	}

	billing := task.PrivateData.BillingContext
	if billing.ModelPrice <= 0 || billing.GroupRatio <= 0 {
		return 0, nil
	}
	cost := billing.ModelPrice * float64(response.Task.Usage.TotalSeconds)
	if response.Task.Usage.InputImageCount > freeInputImages {
		cost += extraImagePrice * float64(response.Task.Usage.InputImageCount-freeInputImages)
	}
	return common.QuotaFromFloatChecked(cost * common.QuotaPerUnit * billing.GroupRatio)
}

func (a *TaskAdaptor) UseCompletionBilling() {}

func normalizeBaseURL(baseURL string) string {
	return strings.TrimRight(baseURL, "/")
}
