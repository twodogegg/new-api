package relay

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/channel"
	"github.com/QuantumNous/new-api/relay/channel/task/taskcommon"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	relaykittypes "github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

func getReferenceVideoURL(req relaycommon.TaskSubmitReq) string {
	if videos := req.VideoURLs(); len(videos) > 0 {
		return videos[0]
	}
	if req.Metadata == nil {
		return ""
	}
	var payload struct {
		Content []struct {
			Type     string `json:"type"`
			VideoURL *struct {
				URL string `json:"url"`
			} `json:"video_url"`
		} `json:"content"`
	}
	data, err := common.Marshal(req.Metadata)
	if err != nil || common.Unmarshal(data, &payload) != nil {
		return ""
	}
	for _, item := range payload.Content {
		if item.Type == "video_url" && item.VideoURL != nil && strings.TrimSpace(item.VideoURL.URL) != "" {
			return item.VideoURL.URL
		}
	}
	return ""
}

func getReferenceVideoDuration(c *gin.Context, url string) (float64, error) {
	data, _, err := service.GetBase64Data(c, relaykittypes.NewURLFileSource(url), "get_reference_video_duration")
	if err != nil {
		return 0, err
	}
	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return 0, fmt.Errorf("decode reference video: %w", err)
	}
	duration, err := common.GetAudioDuration(c.Request.Context(), bytes.NewReader(decoded), ".mp4")
	if err != nil {
		return 0, fmt.Errorf("read reference video duration: %w", err)
	}
	if duration <= 0 {
		return 0, errors.New("reference video duration is invalid")
	}
	if duration > relaycommon.MaxTaskDurationSeconds {
		return 0, fmt.Errorf("reference video duration must not exceed %d seconds", relaycommon.MaxTaskDurationSeconds)
	}
	return duration, nil
}

type TaskSubmitResult struct {
	UpstreamTaskID          string
	TaskData                []byte
	Platform                constant.TaskPlatform
	Quota                   int
	AdjustBillingOnComplete bool
	//PerCallPrice   types.PriceData
}

type h3ContinuationRequest struct {
	Content  []relaycommon.VideoContentItem `json:"content"`
	Duration *int                           `json:"duration"`
}

// ResolveOriginTask 处理基于已有任务的提交（remix / continuation）：
// 查找原始任务、从中提取模型名称、将渠道锁定到原始任务的渠道
// （通过 info.LockedChannel，重试时复用同一渠道并轮换 key），
// 以及提取 OtherRatios（时长、分辨率）。
// 该函数在控制器的重试循环之前调用一次，其结果通过 info 字段和上下文持久化。
func ResolveOriginTask(c *gin.Context, info *relaycommon.RelayInfo) *dto.TaskError {
	// 检测 remix action
	path := c.Request.URL.Path
	if strings.Contains(path, "/v1/videos/") && strings.HasSuffix(path, "/remix") {
		info.Action = constant.TaskActionRemix
	}
	if strings.Contains(path, "/v1/videos/") && strings.HasSuffix(path, "/second-sampling") {
		info.Action = constant.TaskActionSecondSampling
		info.OriginTaskID = c.Param("task_id")
	}
	if strings.Contains(path, "/v1/videos/") && strings.HasSuffix(path, "/continue") {
		info.Action = constant.TaskActionContinuation
		info.OriginTaskID = c.Param("task_id")
		if !strings.HasPrefix(strings.ToLower(c.GetHeader("Content-Type")), "application/json") {
			return service.TaskErrorWrapperLocal(errors.New("Content-Type must be application/json"), "unsupported_media_type", http.StatusUnsupportedMediaType)
		}

		var fields map[string]any
		if err := common.UnmarshalBodyReusable(c, &fields); err != nil {
			return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
		}
		var req h3ContinuationRequest
		if err := common.UnmarshalBodyReusable(c, &req); err != nil {
			return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
		}
		if req.Duration == nil || *req.Duration <= 0 || *req.Duration > relaycommon.MaxTaskDurationSeconds {
			return service.TaskErrorWrapperLocal(fmt.Errorf("duration must be between 1 and %d", relaycommon.MaxTaskDurationSeconds), "invalid_duration", http.StatusBadRequest)
		}
		c.Set("continuation_request", fields)
	}

	// 提取 remix 任务的 video_id
	if info.Action == constant.TaskActionRemix {
		videoID := c.Param("video_id")
		if strings.TrimSpace(videoID) == "" {
			return service.TaskErrorWrapperLocal(fmt.Errorf("video_id is required"), "invalid_request", http.StatusBadRequest)
		}
		info.OriginTaskID = videoID
	}
	if info.Action == constant.TaskActionSecondSampling {
		var req struct {
			TargetResolution string  `json:"target_resolution"`
			DITSteps         int     `json:"dit_steps"`
			Scale            float64 `json:"scale"`
			Redraw           string  `json:"redraw"`
			Front            bool    `json:"front"`
		}
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		if err := common.Unmarshal(body, &req); err != nil {
			return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
		}
		if req.TargetResolution == "" {
			req.TargetResolution = "768P"
		}
		if req.DITSteps == 0 {
			req.DITSteps = 4
		}
		if req.Scale == 0 {
			req.Scale = 2
		}
		if req.Redraw == "" {
			req.Redraw = "保真"
		}
		if !isH3SecondSamplingResolution(req.TargetResolution) {
			return service.TaskErrorWrapperLocal(errors.New("target_resolution must be 480P, 768P, 1080P, or 2K"), "invalid_target_resolution", http.StatusBadRequest)
		}
		if req.DITSteps < 1 || req.DITSteps > 8 || req.Scale < 1 || req.Scale > 4 {
			return service.TaskErrorWrapperLocal(errors.New("dit_steps must be 1~8 and scale must be 1~4"), "invalid_second_sampling_parameters", http.StatusBadRequest)
		}
		c.Set("second_sampling_request", req)
		// 供统一计费/任务快照读取；H3 适配器会使用上面的专用参数构建请求体。
		c.Set("task_request", relaycommon.TaskSubmitReq{
			Model: info.OriginModelName, Resolution: req.TargetResolution,
			Duration: 4, Ratio: "adaptive",
			Content: []relaycommon.VideoContentItem{{Type: "text", Text: "second sampling"}},
		})
	}

	if info.OriginTaskID == "" {
		return nil
	}

	// 查找原始任务
	originTask, exist, err := model.GetByTaskId(info.UserId, info.OriginTaskID)
	if err != nil {
		return service.TaskErrorWrapper(err, "get_origin_task_failed", http.StatusInternalServerError)
	}
	if !exist || originTask == nil {
		return service.TaskErrorWrapperLocal(errors.New("task_origin_not_exist"), "task_not_exist", http.StatusBadRequest)
	}
	if info.Action == constant.TaskActionContinuation && originTask.Status != model.TaskStatusSuccess {
		return service.TaskErrorWrapperLocal(errors.New("origin task must have succeeded before continuation"), "task_not_completed", http.StatusBadRequest)
	}
	// The public task ID is generated by New API, while the provider endpoint
	// requires the original upstream task ID returned by H3. Keep lookup and
	// external routing on the public ID, but send the upstream ID downstream.
	if info.Action == constant.TaskActionSecondSampling || info.Action == constant.TaskActionContinuation {
		upstreamTaskID := originTask.GetUpstreamTaskID()
		if strings.TrimSpace(upstreamTaskID) == "" {
			return service.TaskErrorWrapperLocal(errors.New("origin upstream task id is empty"), "task_not_exist", http.StatusBadRequest)
		}
		info.OriginTaskID = upstreamTaskID
	}
	// ResolveOriginTask runs before RelayTaskSubmit initializes channel metadata.
	// The second-sampling path may need to bind the origin channel here, so make
	// the embedded metadata safe before reading or assigning its fields.
	if info.ChannelMeta == nil {
		info.ChannelMeta = &relaycommon.ChannelMeta{}
	}

	// 从原始任务推导模型名称
	if info.OriginModelName == "" {
		if originTask.Properties.OriginModelName != "" {
			info.OriginModelName = originTask.Properties.OriginModelName
		} else if originTask.Properties.UpstreamModelName != "" {
			info.OriginModelName = originTask.Properties.UpstreamModelName
		} else {
			var taskData map[string]interface{}
			_ = common.Unmarshal(originTask.Data, &taskData)
			if m, ok := taskData["model"].(string); ok && m != "" {
				info.OriginModelName = m
			}
		}
	}
	if info.Action == constant.TaskActionContinuation {
		request, ok := c.Get("continuation_request")
		if !ok {
			return service.TaskErrorWrapperLocal(errors.New("continuation parameters are missing"), "invalid_request", http.StatusBadRequest)
		}
		fields, ok := request.(map[string]any)
		if !ok {
			return service.TaskErrorWrapperLocal(errors.New("invalid continuation parameters"), "invalid_request", http.StatusBadRequest)
		}
		var continuation h3ContinuationRequest
		fieldsData, err := common.Marshal(fields)
		if err != nil || common.Unmarshal(fieldsData, &continuation) != nil {
			return service.TaskErrorWrapperLocal(errors.New("invalid continuation parameters"), "invalid_request", http.StatusBadRequest)
		}
		resolution := "384P"
		ratio := ""
		if snapshot := originTask.PrivateData.VideoRequest; snapshot != nil {
			if snapshot.Resolution != "" {
				resolution = snapshot.Resolution
			}
			ratio = snapshot.Ratio
		}
		c.Set("task_request", relaycommon.TaskSubmitReq{
			Model:      info.OriginModelName,
			Content:    continuation.Content,
			Duration:   *continuation.Duration,
			Resolution: resolution,
			Ratio:      ratio,
		})
	}

	// 锁定到原始任务的渠道（重试时复用同一渠道，轮换 key）
	ch, err := model.GetChannelById(originTask.ChannelId, true)
	if err != nil {
		return service.TaskErrorWrapperLocal(err, "channel_not_found", http.StatusBadRequest)
	}
	if ch.Status != common.ChannelStatusEnabled {
		return service.TaskErrorWrapperLocal(errors.New("the channel of the origin task is disabled"), "task_channel_disable", http.StatusBadRequest)
	}
	info.LockedChannel = ch

	if originTask.ChannelId != info.ChannelId {
		key, _, newAPIError := ch.GetNextEnabledKey()
		if newAPIError != nil {
			return service.TaskErrorWrapper(newAPIError, "channel_no_available_key", newAPIError.StatusCode)
		}
		common.SetContextKey(c, constant.ContextKeyChannelKey, key)
		common.SetContextKey(c, constant.ContextKeyChannelType, ch.Type)
		common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, ch.GetBaseURL())
		common.SetContextKey(c, constant.ContextKeyChannelId, originTask.ChannelId)

		info.ChannelBaseUrl = ch.GetBaseURL()
		info.ChannelId = originTask.ChannelId
		info.ChannelType = ch.Type
		info.ApiKey = key
	}

	// 提取 remix 参数（时长、分辨率 → OtherRatios）
	if info.Action == constant.TaskActionRemix {
		if originTask.PrivateData.BillingContext != nil {
			// 新的 remix 逻辑：直接从原始任务的 BillingContext 中提取 OtherRatios（如果存在）
			for s, f := range originTask.PrivateData.BillingContext.OtherRatios {
				info.PriceData.AddOtherRatio(s, f)
			}
		} else {
			// 旧的 remix 逻辑：直接从 task data 解析 seconds 和 size（如果存在）
			var taskData map[string]interface{}
			_ = common.Unmarshal(originTask.Data, &taskData)
			secondsStr, _ := taskData["seconds"].(string)
			seconds, _ := strconv.Atoi(secondsStr)
			if seconds <= 0 {
				seconds = 4
			}
			// 历史任务数据可能包含未经校验的时长，作为计费乘数前必须钳制
			if seconds > relaycommon.MaxTaskDurationSeconds {
				seconds = relaycommon.MaxTaskDurationSeconds
			}
			sizeStr, _ := taskData["size"].(string)
			info.PriceData.AddOtherRatio("seconds", float64(seconds))
			info.PriceData.AddOtherRatio("size", 1)
			if sizeStr == "1792x1024" || sizeStr == "1024x1792" {
				info.PriceData.AddOtherRatio("size", 1.666667)
			}
		}
	}

	return nil
}

func isH3SecondSamplingResolution(resolution string) bool {
	return resolution == "480P" || resolution == "768P" || resolution == "1080P" || resolution == "2K"
}

// RelayTaskSubmit 完成 task 提交的全部流程（每次尝试调用一次）：
// 刷新渠道元数据 → 确定 platform/adaptor → 验证请求 →
// 估算计费(EstimateBilling) → 计算价格 → 预扣费（仅首次）→
// 构建/发送/解析上游请求 → 提交后计费调整(AdjustBillingOnSubmit)。
// 控制器负责 defer Refund 和成功后 Settle。
func RelayTaskSubmit(c *gin.Context, info *relaycommon.RelayInfo) (*TaskSubmitResult, *dto.TaskError) {
	info.InitChannelMeta(c)
	if c.Request.URL.Path == "/v1/videos" {
		if !constant.IsUnifiedVideoChannel(info.ChannelType) {
			return nil, service.TaskErrorWrapperLocal(
				fmt.Errorf("/v1/videos only supports channels that implement the unified video format"),
				"unsupported_video_channel", http.StatusBadRequest,
			)
		}
	}

	// 1. 先应用模型映射，再按上游模型选择任务协议。
	// MiniMax V1/V2 共用渠道类型，但异步查询协议不同，因此 platform 必须随任务持久化。
	explicitPlatform := constant.TaskPlatform(c.GetString("platform"))
	platform := explicitPlatform
	modelName := info.OriginModelName
	if modelName != "" {
		info.UpstreamModelName = modelName
		if err := helper.ModelMappedHelper(c, info, nil); err != nil {
			return nil, service.TaskErrorWrapperLocal(err, "model_mapping_failed", http.StatusBadRequest)
		}
	}
	if c.Request.URL.Path == "/v1/videos" && !constant.IsUnifiedVideoUpstreamModel(info.ChannelType, info.UpstreamModelName) {
		return nil, service.TaskErrorWrapperLocal(
			fmt.Errorf("channel does not support model %q with the unified video format", info.UpstreamModelName),
			"unsupported_video_channel", http.StatusBadRequest,
		)
	}
	if platform == "" {
		platform = GetTaskPlatformForModel(c, info.UpstreamModelName)
	}
	adaptor := GetTaskAdaptor(platform)
	if adaptor == nil {
		return nil, service.TaskErrorWrapperLocal(fmt.Errorf("invalid api platform: %s", platform), "invalid_api_platform", http.StatusBadRequest)
	}
	adaptor.Init(info)
	if taskErr := adaptor.ValidateRequestAndSetAction(c, info); taskErr != nil {
		return nil, taskErr
	}

	// 2. 无显式模型的旧任务接口仍按 action 推导模型名。
	if modelName == "" {
		modelName = service.CoverTaskActionToModelName(platform, info.Action)
		info.OriginModelName = modelName
		info.UpstreamModelName = modelName
		if err := helper.ModelMappedHelper(c, info, nil); err != nil {
			return nil, service.TaskErrorWrapperLocal(err, "model_mapping_failed", http.StatusBadRequest)
		}
	}

	// 3. 预生成公开 task ID（仅首次）
	if info.PublicTaskID == "" {
		info.PublicTaskID = model.GenerateTaskID()
	}

	// 4. 价格计算：基础模型价格
	info.OriginModelName = modelName
	// 4a. 通用视频按秒计费（video_model_setting.per_second）：
	//     直接按 单价(分辨率) × 秒数 × 分组倍率 计算额度，跳过 OtherRatios 乘积路径。
	//     公式: unit_price(resolution) * seconds * group_ratio * QuotaPerUnit
	videoPerSecondApplied := false
	if operation_setting.IsVideoPerSecondBilling(modelName) {
		taskReq, reqErr := relaycommon.GetTaskRequest(c)
		seconds := 0
		resolution := ""
		if reqErr == nil {
			seconds = operation_setting.ResolveVideoDurationSeconds(taskReq.Seconds, taskReq.Duration, modelName)
			resolution = taskReq.Resolution
			if resolution == "" {
				resolution = taskReq.Size
			}
			if resolution == "" && taskReq.Metadata != nil {
				if r, ok := taskReq.Metadata["resolution"].(string); ok {
					resolution = r
				} else if r, ok := taskReq.Metadata["size"].(string); ok {
					resolution = r
				}
			}
		} else {
			seconds = operation_setting.GetVideoDefaultSeconds(modelName)
		}
		if seconds <= 0 {
			seconds = operation_setting.GetVideoDefaultSeconds(modelName)
		}
		if seconds > relaycommon.MaxTaskDurationSeconds {
			seconds = relaycommon.MaxTaskDurationSeconds
		}
		referenceVideoURL := getReferenceVideoURL(taskReq)
		billableSeconds := seconds
		unitPrice, tierKey := operation_setting.GetVideoPerSecondPrice(modelName, resolution)
		if referenceVideoURL != "" && operation_setting.UsesVideoReferenceBilling(modelName) {
			referenceSeconds, durationErr := getReferenceVideoDuration(c, referenceVideoURL)
			if durationErr != nil {
				return nil, service.TaskErrorWrapperLocal(durationErr, "reference_video_duration_unavailable", http.StatusBadRequest)
			}
			billableSeconds = operation_setting.CalculateVideoBillableSeconds(modelName, seconds, referenceSeconds)
			unitPrice, tierKey = operation_setting.GetVideoReferencePrice(modelName, resolution)
		}
		groupRatioInfo := helper.HandleGroupRatio(c, info)
		quota := 0
		if groupRatioInfo.GroupRatio > 0 {
			var clamp *common.QuotaClamp
			quota, clamp = common.QuotaFromFloatChecked(unitPrice * float64(billableSeconds) * common.QuotaPerUnit * groupRatioInfo.GroupRatio)
			noteTaskQuotaClamp(info, clamp)
		}
		if unitPrice > 0 && groupRatioInfo.GroupRatio > 0 && quota == 0 {
			quota = 1
		}
		// OtherRatios 仅保留可安全记录/复用的字段：
		// - seconds: remix 复用时长；因 videoPerSecondApplied 会跳过乘积与 AdjustBilling，不会二次放大额度
		// - resolution_*: ratio=1.0 仅作日志标记，不参与乘积
		// 切勿写入 usd_per_second 等非倍率元数据（会被 OtherRatios 乘积路径误用）
		otherRatios := map[string]float64{}
		if billableSeconds > 0 {
			otherRatios["seconds"] = float64(billableSeconds)
		}
		if tierKey != "" {
			otherRatios["resolution_"+tierKey] = 1.0
		}
		freeModel := false
		if !operation_setting.GetQuotaSetting().EnableFreeModelPreConsume {
			freeModel = unitPrice == 0 || groupRatioInfo.GroupRatio <= 0
		}
		info.PriceData = types.PriceData{
			FreeModel:      freeModel,
			ModelPrice:     unitPrice, // USD/second；日志侧可直接读 model_price
			UsePrice:       true,
			Quota:          quota,
			GroupRatioInfo: groupRatioInfo,
		}
		for key, ratio := range otherRatios {
			info.PriceData.AddOtherRatio(key, ratio)
		}
		videoPerSecondApplied = true
	} else {
		priceData, err := helper.ModelPriceHelperPerCall(c, info)
		if err != nil {
			return nil, service.TaskErrorWrapper(err, "model_price_error", http.StatusBadRequest)
		}
		info.PriceData = priceData
	}

	// 5. 计费估算：让适配器根据用户请求提供 OtherRatios（时长、分辨率等）
	//    必须在 ModelPriceHelperPerCall 之后调用（它会重建 PriceData）。
	//    ResolveOriginTask 可能已在 remix 路径中预设了 OtherRatios，此处合并。
	//    通用视频按秒计费已自行完成额度计算，跳过适配器估算，避免双重计费。
	if !videoPerSecondApplied {
		if estimatedRatios := adaptor.EstimateBilling(c, info); len(estimatedRatios) > 0 {
			for k, v := range estimatedRatios {
				info.PriceData.AddOtherRatio(k, v)
			}
		}
	}

	// 6. 将 OtherRatios 应用到基础额度（饱和转换，防止溢出成负数）
	if !videoPerSecondApplied && !common.StringsContains(constant.TaskPricePatches, modelName) {
		quotaWithRatios := info.PriceData.ApplyOtherRatiosToFloat(float64(info.PriceData.Quota))
		quota, clamp := common.QuotaFromFloatChecked(quotaWithRatios)
		info.PriceData.Quota = quota
		noteTaskQuotaClamp(info, clamp)
	}

	// 7. 预扣费（仅首次 — 重试时 info.Billing 已存在，跳过）
	if info.Billing == nil && !info.PriceData.FreeModel {
		info.ForcePreConsume = true
		if apiErr := service.PreConsumeBilling(c, info.PriceData.Quota, info); apiErr != nil {
			return nil, service.TaskErrorFromAPIError(apiErr)
		}
	}

	// 8. 构建请求体
	requestBody, err := adaptor.BuildRequestBody(c, info)
	if err != nil {
		return nil, service.TaskErrorWrapper(err, "build_request_failed", http.StatusInternalServerError)
	}

	// 9. 发送请求
	resp, err := adaptor.DoRequest(c, info, requestBody)
	if err != nil {
		return nil, service.TaskErrorWrapper(err, "do_request_failed", http.StatusInternalServerError)
	}
	if resp != nil && resp.StatusCode != http.StatusOK {
		responseBody, _ := io.ReadAll(resp.Body)
		return nil, service.TaskErrorWrapper(fmt.Errorf("%s", string(responseBody)), "fail_to_fetch_task", resp.StatusCode)
	}

	// 10. 返回 OtherRatios 给下游（header 必须在 DoResponse 写 body 之前设置）
	otherRatios := info.PriceData.OtherRatios()
	if otherRatios == nil {
		otherRatios = map[string]float64{}
	}
	ratiosJSON, _ := common.Marshal(otherRatios)
	c.Header("X-New-Api-Other-Ratios", string(ratiosJSON))

	// 11. 解析响应
	upstreamTaskID, taskData, taskErr := adaptor.DoResponse(c, resp, info)
	if taskErr != nil {
		return nil, taskErr
	}

	// 11. 提交后计费调整：让适配器根据上游实际返回调整 OtherRatios
	//     通用视频按秒计费已按 unit_price×seconds×group_ratio 定稿，禁止再走 ratio 重算。
	finalQuota := info.PriceData.Quota
	if !videoPerSecondApplied {
		if adjustedRatios := adaptor.AdjustBillingOnSubmit(info, taskData); len(adjustedRatios) > 0 {
			if adjustedQuota, ok := recalcQuotaFromRatios(info, adjustedRatios); ok {
				// 基于调整后的 ratios 重新计算 quota
				finalQuota = adjustedQuota
				info.PriceData.ReplaceOtherRatios(adjustedRatios)
				info.PriceData.Quota = finalQuota
			}
		}
	}

	_, adjustBillingOnComplete := adaptor.(channel.CompletionBillingAdaptor)
	return &TaskSubmitResult{
		UpstreamTaskID:          upstreamTaskID,
		TaskData:                taskData,
		Platform:                platform,
		Quota:                   finalQuota,
		AdjustBillingOnComplete: adjustBillingOnComplete,
	}, nil
}

// recalcQuotaFromRatios 根据 adjustedRatios 重新计算 quota。
// 公式: baseQuota × ∏(ratio) — 其中 baseQuota 是不含 OtherRatios 的基础额度。
func recalcQuotaFromRatios(info *relaycommon.RelayInfo, ratios map[string]float64) (int, bool) {
	// 从 PriceData 获取不含 OtherRatios 的基础价格
	baseQuota := info.PriceData.RemoveOtherRatiosFromFloat(float64(info.PriceData.Quota))
	priceData := info.PriceData
	if !priceData.ReplaceOtherRatios(ratios) {
		return 0, false
	}
	// 应用新的 ratios
	result := priceData.ApplyOtherRatiosToFloat(baseQuota)
	quota, clamp := common.QuotaFromFloatChecked(result)
	noteTaskQuotaClamp(info, clamp)
	return quota, true
}

// noteTaskQuotaClamp records the first quota saturation event onto the task's
// RelayInfo so LogTaskConsumption can surface it on the submit log's
// admin_info. First non-nil clamp wins.
func noteTaskQuotaClamp(info *relaycommon.RelayInfo, clamp *common.QuotaClamp) {
	if clamp == nil || info == nil {
		return
	}
	if info.QuotaClamp == nil {
		info.QuotaClamp = clamp
	}
}

var fetchRespBuilders = map[int]func(c *gin.Context) (respBody []byte, taskResp *dto.TaskError){
	relayconstant.RelayModeSunoFetchByID:  sunoFetchByIDRespBodyBuilder,
	relayconstant.RelayModeSunoFetch:      sunoFetchRespBodyBuilder,
	relayconstant.RelayModeVideoFetchByID: videoFetchByIDRespBodyBuilder,
}

func RelayTaskFetch(c *gin.Context, relayMode int) (taskResp *dto.TaskError) {
	respBuilder, ok := fetchRespBuilders[relayMode]
	if !ok {
		taskResp = service.TaskErrorWrapperLocal(errors.New("invalid_relay_mode"), "invalid_relay_mode", http.StatusBadRequest)
	}

	respBody, taskErr := respBuilder(c)
	if taskErr != nil {
		return taskErr
	}
	if len(respBody) == 0 {
		respBody = []byte("{\"code\":\"success\",\"data\":null}")
	}

	c.Writer.Header().Set("Content-Type", "application/json")
	_, err := io.Copy(c.Writer, bytes.NewBuffer(respBody))
	if err != nil {
		taskResp = service.TaskErrorWrapper(err, "copy_response_body_failed", http.StatusInternalServerError)
		return
	}
	return
}

func sunoFetchRespBodyBuilder(c *gin.Context) (respBody []byte, taskResp *dto.TaskError) {
	userId := c.GetInt("id")
	var condition = struct {
		IDs    []any  `json:"ids"`
		Action string `json:"action"`
	}{}
	err := c.BindJSON(&condition)
	if err != nil {
		taskResp = service.TaskErrorWrapper(err, "invalid_request", http.StatusBadRequest)
		return
	}
	var tasks []any
	if len(condition.IDs) > 0 {
		taskModels, err := model.GetByTaskIds(userId, condition.IDs)
		if err != nil {
			taskResp = service.TaskErrorWrapper(err, "get_tasks_failed", http.StatusInternalServerError)
			return
		}
		for _, task := range taskModels {
			tasks = append(tasks, TaskModel2Dto(task))
		}
	} else {
		tasks = make([]any, 0)
	}
	respBody, err = common.Marshal(dto.TaskResponse[[]any]{
		Code: "success",
		Data: tasks,
	})
	return
}

func sunoFetchByIDRespBodyBuilder(c *gin.Context) (respBody []byte, taskResp *dto.TaskError) {
	taskId := c.Param("id")
	userId := c.GetInt("id")

	originTask, exist, err := model.GetByTaskId(userId, taskId)
	if err != nil {
		taskResp = service.TaskErrorWrapper(err, "get_task_failed", http.StatusInternalServerError)
		return
	}
	if !exist {
		taskResp = service.TaskErrorWrapperLocal(errors.New("task_not_exist"), "task_not_exist", http.StatusBadRequest)
		return
	}

	respBody, err = common.Marshal(dto.TaskResponse[any]{
		Code: "success",
		Data: TaskModel2Dto(originTask),
	})
	return
}

func videoFetchByIDRespBodyBuilder(c *gin.Context) (respBody []byte, taskResp *dto.TaskError) {
	taskId := c.Param("task_id")
	if taskId == "" {
		taskId = c.GetString("task_id")
	}
	userId := c.GetInt("id")

	originTask, exist, err := model.GetByTaskId(userId, taskId)
	if err != nil {
		taskResp = service.TaskErrorWrapper(err, "get_task_failed", http.StatusInternalServerError)
		return
	}
	if !exist {
		taskResp = service.TaskErrorWrapperLocal(errors.New("task_not_exist"), "task_not_exist", http.StatusBadRequest)
		return
	}

	isUnifiedVideoAPI := strings.HasPrefix(c.Request.RequestURI, "/v1/videos/")
	if isUnifiedVideoAPI {
		channelModel, channelErr := model.GetChannelById(originTask.ChannelId, true)
		if channelErr != nil {
			taskResp = service.TaskErrorWrapper(channelErr, "get_channel_failed", http.StatusInternalServerError)
			return
		}
		if !constant.IsUnifiedVideoTask(channelModel.Type, originTask.Platform) {
			taskResp = service.TaskErrorWrapperLocal(fmt.Errorf("task channel does not support the unified video format"), "unsupported_video_channel", http.StatusBadRequest)
			return
		}
	}

	// Gemini/Vertex 支持实时查询：用户 fetch 时直接从上游拉取最新状态
	if realtimeResp := tryRealtimeFetch(originTask, isUnifiedVideoAPI); len(realtimeResp) > 0 {
		respBody = realtimeResp
		return
	}

	// 统一视频 API 格式：由各渠道适配器转换为火山风格的任务响应。
	if isUnifiedVideoAPI {
		adaptor := GetTaskAdaptor(originTask.Platform)
		if adaptor == nil {
			taskResp = service.TaskErrorWrapperLocal(fmt.Errorf("invalid channel id: %d", originTask.ChannelId), "invalid_channel_id", http.StatusBadRequest)
			return
		}
		if converter, ok := adaptor.(channel.OpenAIVideoConverter); ok {
			openAIVideoData, err := converter.ConvertToOpenAIVideo(originTask)
			if err != nil {
				taskResp = service.TaskErrorWrapper(err, "convert_to_openai_video_failed", http.StatusInternalServerError)
				return
			}
			respBody = openAIVideoData
			return
		}
		taskResp = service.TaskErrorWrapperLocal(fmt.Errorf("not_implemented:%s", originTask.Platform), "not_implemented", http.StatusNotImplemented)
		return
	}

	// 通用 TaskDto 格式
	respBody, err = common.Marshal(dto.TaskResponse[any]{
		Code: "success",
		Data: TaskModel2Dto(originTask),
	})
	if err != nil {
		taskResp = service.TaskErrorWrapper(err, "marshal_response_failed", http.StatusInternalServerError)
	}
	return
}

// tryRealtimeFetch 尝试从上游实时拉取 Gemini/Vertex 任务状态。
// 仅当渠道类型为 Gemini 或 Vertex 时触发；其他渠道或出错时返回 nil。
// 当非 OpenAI Video API 时，还会构建自定义格式的响应体。
func tryRealtimeFetch(task *model.Task, isUnifiedVideoAPI bool) []byte {
	channelModel, err := model.GetChannelById(task.ChannelId, true)
	if err != nil {
		return nil
	}
	if channelModel.Type != constant.ChannelTypeVertexAi && channelModel.Type != constant.ChannelTypeGemini {
		return nil
	}

	baseURL := constant.ChannelBaseURLs[channelModel.Type]
	if channelModel.GetBaseURL() != "" {
		baseURL = channelModel.GetBaseURL()
	}
	proxy := channelModel.GetSetting().Proxy
	adaptor := GetTaskAdaptor(constant.TaskPlatform(strconv.Itoa(channelModel.Type)))
	if adaptor == nil {
		return nil
	}

	resp, err := adaptor.FetchTask(baseURL, channelModel.Key, map[string]any{
		"task_id": task.GetUpstreamTaskID(),
		"action":  task.Action,
	}, proxy)
	if err != nil || resp == nil {
		return nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil
	}

	ti, err := adaptor.ParseTaskResult(body)
	if err != nil || ti == nil {
		return nil
	}

	snap := task.Snapshot()

	// 将上游最新状态更新到 task
	if ti.Status != "" {
		task.Status = model.TaskStatus(ti.Status)
	}
	if ti.Progress != "" {
		task.Progress = ti.Progress
	}
	if strings.HasPrefix(ti.Url, "data:") {
		// data: URI — kept in Data, not ResultURL
	} else if ti.Url != "" {
		task.PrivateData.ResultURL = ti.Url
	} else if task.Status == model.TaskStatusSuccess {
		// No URL from adaptor — construct proxy URL using public task ID
		task.PrivateData.ResultURL = taskcommon.BuildProxyURL(task.TaskID)
	}

	if !snap.Equal(task.Snapshot()) {
		_, _ = task.UpdateWithStatus(snap.Status)
	}

	// 统一视频 API 由调用者的 ConvertToOpenAIVideo 分支处理。
	if isUnifiedVideoAPI {
		return nil
	}

	// 非 OpenAI Video API: 构建自定义格式响应
	format := detectVideoFormat(body)
	out := map[string]any{
		"error":    nil,
		"format":   format,
		"metadata": nil,
		"status":   mapTaskStatusToSimple(task.Status),
		"task_id":  task.TaskID,
		"url":      task.GetResultURL(),
	}
	respBody, _ := common.Marshal(dto.TaskResponse[any]{
		Code: "success",
		Data: out,
	})
	return respBody
}

// detectVideoFormat 从 Gemini/Vertex 原始响应中探测视频格式
func detectVideoFormat(rawBody []byte) string {
	var raw map[string]any
	if err := common.Unmarshal(rawBody, &raw); err != nil {
		return "mp4"
	}
	respObj, ok := raw["response"].(map[string]any)
	if !ok {
		return "mp4"
	}
	vids, ok := respObj["videos"].([]any)
	if !ok || len(vids) == 0 {
		return "mp4"
	}
	v0, ok := vids[0].(map[string]any)
	if !ok {
		return "mp4"
	}
	mt, ok := v0["mimeType"].(string)
	if !ok || mt == "" || strings.Contains(mt, "mp4") {
		return "mp4"
	}
	return mt
}

// mapTaskStatusToSimple 将内部 TaskStatus 映射为简化状态字符串
func mapTaskStatusToSimple(status model.TaskStatus) string {
	switch status {
	case model.TaskStatusSuccess:
		return "succeeded"
	case model.TaskStatusFailure:
		return "failed"
	case model.TaskStatusQueued, model.TaskStatusSubmitted:
		return "queued"
	default:
		return "processing"
	}
}

func TaskModel2Dto(task *model.Task) *dto.TaskDto {
	data := task.Data
	if adaptor := GetTaskAdaptor(task.Platform); adaptor != nil {
		if _, ok := adaptor.(channel.OpenAIVideoConverter); ok {
			data = redactVideoResponseBody(task.Data, task.TaskID)
		}
	}
	modelName := task.ModelName
	if modelName == "" {
		modelName = task.Properties.OriginModelName
	}
	duration := task.Duration
	if duration == 0 && task.PrivateData.VideoRequest != nil {
		duration = task.PrivateData.VideoRequest.Duration
	}
	return &dto.TaskDto{
		ID:         task.ID,
		CreatedAt:  task.CreatedAt,
		UpdatedAt:  task.UpdatedAt,
		TaskID:     task.TaskID,
		Platform:   string(task.Platform),
		ModelName:  modelName,
		Duration:   duration,
		UserId:     task.UserId,
		Group:      task.Group,
		ChannelId:  task.ChannelId,
		Quota:      task.Quota,
		Action:     task.Action,
		Status:     string(task.Status),
		FailReason: relaycommon.SanitizeLogText(task.FailReason),
		ResultURL:  task.GetResultURL(),
		SubmitTime: task.SubmitTime,
		StartTime:  task.StartTime,
		FinishTime: task.FinishTime,
		Progress:   task.Progress,
		Properties: task.Properties,
		Username:   task.Username,
		Data:       data,
	}
}

func TaskModel2AdminDetailDto(task *model.Task) *dto.TaskDetailDto {
	detail := &dto.TaskDetailDto{
		TaskDto:            TaskModel2Dto(task),
		UpstreamTaskID:     task.GetUpstreamTaskID(),
		LastPollingError:   relaycommon.SanitizeLogText(task.PrivateData.LastPollingError),
		LastPollingErrorAt: task.PrivateData.LastPollingErrorAt,
	}
	// The result is served through the authenticated video proxy. Do not expose
	// a direct upstream URL here because it can carry a time-limited signature.
	detail.ResultURL = ""
	detail.Data = redactTaskDetailResponse(detail.Data)
	if request := task.PrivateData.VideoRequest; request != nil {
		detail.Request = &dto.TaskRequestSnapshotDto{
			Model:         request.Model,
			Prompt:        request.Prompt,
			Duration:      request.Duration,
			Ratio:         request.Ratio,
			Resolution:    request.Resolution,
			GenerateAudio: request.GenerateAudio,
			Watermark:     request.Watermark,
			Seed:          request.Seed,
			GuidanceScale: request.GuidanceScale,
		}
		for _, item := range request.Content {
			detail.Request.Content = append(detail.Request.Content, dto.TaskRequestContentItemDto{
				Type: item.Type,
				Role: item.Role,
				Text: item.Text,
				URL:  item.URL,
			})
		}
	}
	return detail
}

func redactTaskDetailResponse(data []byte) []byte {
	if len(data) == 0 {
		return data
	}
	var body any
	if err := common.Unmarshal(data, &body); err != nil {
		return nil
	}
	body = redactTaskDetailValue(body)
	redacted, err := common.Marshal(body)
	if err != nil {
		return nil
	}
	return redacted
}

func redactTaskDetailValue(value any) any {
	switch current := value.(type) {
	case map[string]any:
		for key, child := range current {
			if isSensitiveTaskDetailKey(key) {
				current[key] = "***masked***"
				continue
			}
			current[key] = redactTaskDetailValue(child)
		}
		return current
	case []any:
		for index, child := range current {
			current[index] = redactTaskDetailValue(child)
		}
		return current
	case string:
		return relaycommon.SanitizeLogText(current)
	}
	return value
}

func isSensitiveTaskDetailKey(key string) bool {
	normalized := strings.NewReplacer("-", "", "_", "").Replace(strings.ToLower(strings.TrimSpace(key)))
	switch normalized {
	case "key", "apikey", "authorization", "accesstoken", "refreshtoken", "idtoken", "token", "bearertoken", "clientsecret", "secret", "password", "passwd", "credential", "credentials", "xamzsecuritytoken":
		return true
	default:
		return strings.Contains(normalized, "secret") ||
			strings.Contains(normalized, "credential") ||
			strings.HasSuffix(normalized, "apikey")
	}
}

func redactVideoResponseBody(data []byte, publicTaskID string) []byte {
	if len(data) == 0 {
		return data
	}
	var body interface{}
	if err := common.Unmarshal(data, &body); err != nil {
		return nil
	}
	switch body.(type) {
	case map[string]interface{}, []interface{}:
		redactVideoTaskIDs(body, publicTaskID)
	default:
		return nil
	}
	redacted, err := common.Marshal(body)
	if err != nil {
		return nil
	}
	return redacted
}

func redactVideoTaskIDs(value interface{}, publicTaskID string) {
	switch value := value.(type) {
	case map[string]interface{}:
		for key, child := range value {
			if key == "id" || key == "task_id" {
				value[key] = publicTaskID
				continue
			}
			redactVideoTaskIDs(child, publicTaskID)
		}
	case []interface{}:
		for _, child := range value {
			redactVideoTaskIDs(child, publicTaskID)
		}
	}
}
