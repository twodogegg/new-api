package relay

import (
	"bytes"
	"context"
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
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relay/channel"
	"github.com/QuantumNous/new-api/relay/channel/task/taskcommon"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relay/requestplugin"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	relaykittypes "github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/billing_setting"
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

// originVideoID reads the origin task id from the video sub-resource routes.
// The wildcard name is :video_id on shared segments; older registrations may
// still use :task_id.
func originVideoID(c *gin.Context) string {
	if id := c.Param("video_id"); id != "" {
		return id
	}
	return c.Param("task_id")
}

type TaskSubmitResult struct {
	UpstreamTaskID string
	TaskData       []byte
	ClientResponse any
	Platform       constant.TaskPlatform
	Quota          int
	Immediate      *relaycommon.TaskInfo
	PluginState    []byte
	// darl fork: local Go adaptors settle completion deltas through the
	// polling path instead of the plugin immediate-settlement flow.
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
		info.OriginTaskID = originVideoID(c)
	}
	if strings.Contains(path, "/v1/videos/") && strings.HasSuffix(path, "/continue") {
		info.Action = constant.TaskActionContinuation
		info.OriginTaskID = originVideoID(c)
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
		if err := common.UnmarshalBodyReusable(c, &req); err != nil {
			return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
		}
		var supplied map[string]any
		if err := common.UnmarshalBodyReusable(c, &supplied); err != nil {
			return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
		}
		_, scaleSupplied := supplied["scale"]
		c.Set("second_sampling_scale_supplied", scaleSupplied)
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
		return service.TaskErrorWrapper(err, "get_origin_task_failed", http.StatusInternalServerError, common.UpstreamAddresses(c)...)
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
			var taskData map[string]any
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
	// Origin-task routes can bind the channel before the distributor has set
	// its settings. Preserve prepared settings but populate missing metadata.
	if _, ok := common.GetContextKeyType[kitdto.ChannelSettings](c, constant.ContextKeyChannelSetting); !ok {
		common.SetContextKey(c, constant.ContextKeyChannelSetting, ch.GetSetting())
	}
	if _, ok := common.GetContextKeyType[kitdto.ChannelOtherSettings](c, constant.ContextKeyChannelOtherSetting); !ok {
		common.SetContextKey(c, constant.ContextKeyChannelOtherSetting, ch.GetOtherSettings())
	}
	if ch.Type == constant.ChannelTypeTaskPlugin && (info.Action == constant.TaskActionSecondSampling || info.Action == constant.TaskActionContinuation) {
		key := ch.GetSetting().TaskPluginKey
		if key == "" || key != string(originTask.Platform) {
			return service.TaskErrorWrapperLocal(errors.New("origin task plugin does not match channel"), "task_channel_mismatch", http.StatusBadRequest)
		}
		generation := jsplugin.DefaultRegistry.Generation()
		plugin, ok := ResolveTaskPluginForPlatform(generation, originTask.Platform)
		if !ok {
			return service.TaskErrorWrapperLocal(errors.New("origin task plugin is unavailable"), "task_plugin_disabled", http.StatusBadRequest)
		}
		c.Set("task_plugin_key", key)
		c.Set(jsplugin.ContextKeyPinnedPlugin, jsplugin.PinnedPlugin{Generation: generation, Plugin: plugin})
		if key == "local-h3" && info.Action == constant.TaskActionSecondSampling && !c.GetBool("second_sampling_scale_supplied") {
			request, _ := c.Get("second_sampling_request")
			requestData, err := common.Marshal(request)
			if err != nil {
				return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
			}
			var fields map[string]any
			if err := common.Unmarshal(requestData, &fields); err != nil {
				return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
			}
			delete(fields, "scale")
			c.Set("second_sampling_request", fields)
		}
	}

	if originTask.ChannelId != info.ChannelId {
		key, _, newAPIError := ch.GetNextEnabledKey()
		if newAPIError != nil {
			return service.TaskErrorWrapper(newAPIError, "channel_no_available_key", newAPIError.StatusCode, common.UpstreamAddresses(c)...)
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
			var taskData map[string]any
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

// darl fork: keep only the shared request-shape and billing checks above;
// model capabilities and parameters belong to the upstream service.
func isH3SecondSamplingResolution(resolution string) bool {
	return resolution == "480P" || resolution == "768P" || resolution == "1080P" || resolution == "2K"
}

// ApplyChannelPin copies plugin-declared origin-task facts from the prepare
// context onto RelayInfo and, when the resolved pin retries on the same
// channel, writes LockedChannel. ResolveOriginTask is unchanged.
func ApplyChannelPin(c *gin.Context, info *relaycommon.RelayInfo) *dto.TaskError {
	if info == nil {
		return nil
	}
	if info.TaskRelayInfo == nil {
		info.TaskRelayInfo = &relaycommon.TaskRelayInfo{}
	}
	if tasks, ok := common.GetContextKeyType[[]*model.Task](c, constant.ContextKeyOriginTasks); ok {
		refs := make([]relaycommon.OriginTaskRef, 0, len(tasks))
		for _, task := range tasks {
			if task == nil {
				continue
			}
			refs = append(refs, relaycommon.OriginTaskRef{
				TaskID:         task.TaskID,
				UpstreamTaskID: task.GetUpstreamTaskID(),
				Action:         task.Action,
				Status:         string(task.Status),
				Data:           append([]byte(nil), task.Data...),
			})
		}
		info.OriginTasks = refs
	}
	pin, found, _ := service.GetChannelConstraints(c).ResolvedPin()
	if !found || pin.RetryMode != dto.PinRetrySameChannel {
		return nil
	}
	ch, err := model.CacheGetChannel(pin.ChannelId)
	if err != nil {
		return service.TaskErrorWrapperLocal(err, "origin_task_channel_disabled", http.StatusBadRequest)
	}
	if ch.Status != common.ChannelStatusEnabled {
		return service.TaskErrorWrapperLocal(errors.New("the channel of the origin task is disabled"), "origin_task_channel_disabled", http.StatusBadRequest)
	}
	info.LockedChannel = ch
	return nil
}

// ApplyOriginTaskAffinity is the compatibility name for ApplyChannelPin.
func ApplyOriginTaskAffinity(c *gin.Context, info *relaycommon.RelayInfo) *dto.TaskError {
	return ApplyChannelPin(c, info)
}

// RelayTaskSubmit 完成 task 提交的全部流程（每次尝试调用一次）：
// 刷新渠道元数据 → 确定 platform/adaptor → 验证请求 →
// 估算计费(EstimateBilling) → 计算价格 → 预扣费（重试时补足差额）→
// 构建/发送/解析上游请求 → 提交后计费调整(AdjustBillingOnSubmit)。
// 共享控制器编排负责未落库退款、最终额度预留、落库和结算。
func RelayTaskSubmit(c *gin.Context, info *relaycommon.RelayInfo) (*TaskSubmitResult, *dto.TaskError) {
	info.InitChannelMeta(c)
	// darl fork: the unified-video channel checks only apply to local video
	// channels. Plugin-pinned requests on /v1/videos follow the plugin flow.
	pinnedValue, _ := c.Get(jsplugin.ContextKeyPinnedPlugin)
	pinnedPlugin, _ := pinnedValue.(jsplugin.PinnedPlugin)
	isLocalVideoPath := c.Request.URL.Path == "/v1/videos" && pinnedPlugin.Plugin == nil
	if isLocalVideoPath && !constant.IsUnifiedVideoChannel(info.ChannelType) {
		return nil, service.TaskErrorWrapperLocal(
			fmt.Errorf("/v1/videos only supports channels that implement the unified video format"),
			"unsupported_video_channel", http.StatusBadRequest,
		)
	}

	// The attempt's late request plugins see the client body before it is
	// validated and priced; a changed body is decoded again.
	if changed, apiErr := requestplugin.TaskAttempt(c, info); apiErr != nil {
		return nil, requestplugin.TaskError(apiErr)
	} else if changed {
		if taskErr := middleware.RefreshTaskPluginRequest(c); taskErr != nil {
			return nil, taskErr
		}
	}

	// 1. 确定 platform → 创建适配器 → 验证请求
	platform := constant.TaskPlatform(c.GetString("platform"))
	if platform == "" {
		platform = GetTaskPlatform(c)
	}
	platform, adaptor := getTaskAdaptorForRequest(c, platform)
	if adaptor == nil {
		code, message := TaskPlatformUnavailableError(platform)
		return nil, service.TaskErrorWrapperLocal(errors.New(message), code, http.StatusBadRequest)
	}
	// buildSubmitRequest runs during validation and the unreleased plugin
	// contract exposes this host-generated id to that hook.
	if info.PublicTaskID == "" {
		info.PublicTaskID = model.GenerateTaskID()
	}
	adaptor.Init(info)
	// Plugin submit hooks run during ValidateRequestAndSetAction and cache the
	// upstream body. OriginModelName is already seeded on that line (protocol
	// resolved_task_model, legacy submit, or GenRelayInfo original_model), so
	// map before validation. The empty-name CoverTaskActionToModelName
	// synthesis happens after validate and cannot move; skip the late block
	// when early mapping ran so a chain is never applied twice.
	mappedBeforeValidate := info.OriginModelName != ""
	if mappedBeforeValidate {
		info.UpstreamModelName = info.OriginModelName
		if err := helper.ModelMappedHelper(c, info, nil); err != nil {
			return nil, service.TaskErrorWrapperLocal(err, "model_mapping_failed", http.StatusBadRequest)
		}
	}
	if taskErr := adaptor.ValidateRequestAndSetAction(c, info); taskErr != nil {
		return nil, taskErr
	}

	// 2. 无显式模型的旧任务接口仍按 action 推导模型名。
	modelName := info.OriginModelName
	if modelName == "" {
		modelName = service.CoverTaskActionToModelName(platform, info.Action)
	}

	if !mappedBeforeValidate {
		info.OriginModelName = modelName
		info.UpstreamModelName = modelName
		if err := helper.ModelMappedHelper(c, info, nil); err != nil {
			return nil, service.TaskErrorWrapperLocal(err, "model_mapping_failed", http.StatusBadRequest)
		}
	}
	if isLocalVideoPath && !constant.IsUnifiedVideoUpstreamModel(info.ChannelType, info.UpstreamModelName) {
		return nil, service.TaskErrorWrapperLocal(
			fmt.Errorf("channel does not support model %q with the unified video format", info.UpstreamModelName),
			"unsupported_video_channel", http.StatusBadRequest,
		)
	}

	// 4. 价格计算：基础模型价格。重试可能换了插件或渠道，每次尝试都重新定价，
	//    不沿用上一次尝试的表达式快照。
	info.OriginModelName = modelName
	// darl fork: 4a. 通用视频按秒计费（video_model_setting.per_second）：
	//     直接按 单价(分辨率) × 秒数 × 分组倍率 计算额度，跳过 OtherRatios 乘积路径。
	//     公式: unit_price(resolution) * seconds * group_ratio * QuotaPerUnit
	videoPerSecondApplied := false
	if operation_setting.IsVideoPerSecondBilling(modelName) {
		taskReq, reqErr := relaycommon.GetTaskRequest(c)
		if reqErr != nil && pinnedPlugin.Plugin != nil {
			// Plugin decoders keep their own request shape in task_request.
			// Local per-second pricing still reads the client's unified request.
			reqErr = common.UnmarshalBodyReusable(c, &taskReq)
		}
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
		info.TieredBillingSnapshot = nil
		var priceData types.PriceData
		var err error
		pluginKey := c.GetString("task_plugin_key")
		pinnedValue, _ := c.Get(jsplugin.ContextKeyPinnedPlugin)
		pinnedPlugin, _ := pinnedValue.(jsplugin.PinnedPlugin)
		if pinnedPlugin.Plugin != nil {
			pluginKey = pinnedPlugin.Plugin.Meta.Key
		}
		exprStr, overridden, exists := billing_setting.ResolveTaskBillingExpr(pluginKey, modelName, info.UpstreamModelName)
		useTiered := exists || billing_setting.GetBillingMode(modelName) == billing_setting.BillingModeTieredExpr
		// A plugin that also relays the model charges its chat requests with the
		// model-level price. Its tasks share only a per-call price or a usage
		// expression; any other price would charge them a chat price.
		relaysModel := pinnedPlugin.Plugin != nil && pinnedPlugin.Plugin.Meta.RelaysModel(modelName)
		if exists && !billing_setting.TaskPriceExpr(exprStr, overridden, relaysModel) {
			err = errors.New(i18n.T(c, i18n.MsgRelayTaskPriceNotConfigured, map[string]any{"Model": modelName, "Plugin": pluginKey}))
			return nil, service.TaskErrorWrapper(err, "model_price_error", http.StatusBadRequest, common.UpstreamAddresses(c)...)
		}
		if useTiered {
			provider, supported := adaptor.(channel.TaskUsageFactsProvider)
			if billingexpr.UsesFixedPricing(exprStr) {
				return nil, service.TaskErrorWrapper(fmt.Errorf("fixed pricing is not supported for task usage expressions"), "model_price_error", http.StatusBadRequest, common.UpstreamAddresses(c)...)
			}
			if !exists || !supported {
				return nil, service.TaskErrorWrapper(fmt.Errorf("task model %s has no usage expression or meter", modelName), "model_price_error", http.StatusBadRequest, common.UpstreamAddresses(c)...)
			}
			sharedModel := pinnedPlugin.Generation.SharedModel(modelName) || pinnedPlugin.Generation.SharedModel(info.UpstreamModelName)
			if sharedModel && pinnedPlugin.Plugin != nil {
				schema, _ := pinnedPlugin.Plugin.Meta.UsageForModels(info.UpstreamModelName, modelName)
				if !billing_setting.TaskExprCompatible(exprStr, schema) {
					return nil, service.TaskErrorWrapper(fmt.Errorf("task model %s pricing is not configured for plugin %s", modelName, pluginKey), "model_price_error", http.StatusBadRequest, common.UpstreamAddresses(c)...)
				}
			}
			var facts map[string]any
			if validatedProvider, ok := adaptor.(channel.TaskValidatedUsageFactsProvider); ok {
				facts, err = validatedProvider.ExtractUsageFactsValidated(c, info)
				if err != nil {
					return nil, service.TaskErrorWrapperLocal(err, "plugin_usage_invalid", http.StatusBadRequest)
				}
			} else {
				facts = provider.ExtractUsageFacts(c, info)
			}
			cost, trace, runErr := billingexpr.RunExprWithRequest(exprStr, billingexpr.TokenParams{}, billingexpr.RequestInput{Usage: facts})
			if runErr != nil || cost < 0 {
				if runErr == nil {
					runErr = fmt.Errorf("negative task expression result")
				}
				return nil, service.TaskErrorWrapper(runErr, "model_price_error", http.StatusBadRequest, common.UpstreamAddresses(c)...)
			}
			groupRatioInfo := helper.HandleGroupRatio(c, info)
			quota, clamp := common.QuotaRoundChecked(cost * common.QuotaPerUnit * groupRatioInfo.GroupRatio)
			noteTaskQuotaClamp(info, clamp)
			priceData = types.PriceData{Quota: quota, QuotaToPreConsume: quota, GroupRatioInfo: groupRatioInfo}
			info.TieredBillingSnapshot = &billingexpr.BillingSnapshot{BillingMode: billing_setting.BillingModeTieredExpr, ModelName: modelName, ExprString: exprStr, ExprHash: billingexpr.ExprHashString(exprStr), GroupRatio: groupRatioInfo.GroupRatio, EstimatedQuotaBeforeGroup: cost * common.QuotaPerUnit, EstimatedQuotaAfterGroup: quota, EstimatedTier: trace.MatchedTier, QuotaPerUnit: common.QuotaPerUnit, ExprVersion: billingexpr.ExprVersion(exprStr), TaskUsageBilling: true, UsageFacts: facts}
		} else {
			priceData, err = helper.ModelPriceHelperPerCall(c, info)
			if err == nil && relaysModel && !priceData.UsePrice {
				err = errors.New(i18n.T(c, i18n.MsgRelayTaskPriceNotConfigured, map[string]any{"Model": modelName, "Plugin": pluginKey}))
			}
			if err != nil {
				return nil, service.TaskErrorWrapper(err, "model_price_error", http.StatusBadRequest, common.UpstreamAddresses(c)...)
			}
		}
		info.PriceData = priceData
	}

	// 5. 计费估算：让适配器根据用户请求提供 OtherRatios（时长、分辨率等）
	//    必须在 ModelPriceHelperPerCall 之后调用（它会重建 PriceData）。
	//    ResolveOriginTask 可能已在 remix 路径中预设了 OtherRatios，此处合并。
	//    通用视频按秒计费已自行完成额度计算，跳过适配器估算，避免双重计费。
	if !videoPerSecondApplied && info.TieredBillingSnapshot == nil {
		var estimatedRatios map[string]float64
		if validatedProvider, ok := adaptor.(channel.TaskValidatedBillingProvider); ok {
			var estimateErr error
			estimatedRatios, estimateErr = validatedProvider.EstimateBillingValidated(c, info)
			if estimateErr != nil {
				return nil, service.TaskErrorWrapperLocal(estimateErr, "plugin_usage_invalid", http.StatusBadRequest)
			}
		} else {
			estimatedRatios = adaptor.EstimateBilling(c, info)
		}
		if len(estimatedRatios) > 0 {
			for k, v := range estimatedRatios {
				info.PriceData.AddOtherRatio(k, v)
			}
		}
	}

	// 6. 将 OtherRatios 应用到基础额度（饱和转换，防止溢出成负数）
	if !videoPerSecondApplied && info.TieredBillingSnapshot == nil && !common.StringsContains(constant.TaskPricePatches, modelName) {
		quotaWithRatios := info.PriceData.ApplyOtherRatiosToFloat(float64(info.PriceData.Quota))
		quota, clamp := common.QuotaFromFloatChecked(quotaWithRatios)
		info.PriceData.Quota = quota
		noteTaskQuotaClamp(info, clamp)
	}

	// 7. 预扣费：首次尝试创建计费会话；重试时会话已存在，换到更贵的渠道要在
	//    发起上游请求前补足预扣，余额不足就不发请求。
	if info.Billing != nil || !info.PriceData.FreeModel {
		info.ForcePreConsume = true
		if apiErr := service.PreConsumeBilling(c, info.PriceData.Quota, info); apiErr != nil {
			return nil, service.TaskErrorFromAPIError(apiErr)
		}
	}

	// 8. 构建请求体
	service.PrepareTaskVideoReferences(c, info)
	requestBody, err := adaptor.BuildRequestBody(c, info)
	if err != nil {
		return nil, service.TaskErrorWrapper(err, "build_request_failed", http.StatusInternalServerError, common.UpstreamAddresses(c)...)
	}
	// The egress request plugins check the body the attempt sends; the
	// reservation of a stopped attempt is refunded.
	requestBody, apiErr := requestplugin.TaskEgress(c, info, requestBody)
	if apiErr != nil {
		return nil, requestplugin.TaskError(apiErr)
	}

	// 9. 发送请求
	resp, err := adaptor.DoRequest(c, info, requestBody)
	if err != nil {
		return nil, service.TaskErrorWrapper(err, "do_request_failed", http.StatusInternalServerError, common.UpstreamAddresses(c)...)
	}
	if resp == nil {
		return nil, service.TaskErrorWrapperLocal(errors.New("upstream returned an empty response"), "fail_to_fetch_task", http.StatusBadGateway)
	}
	defer resp.Body.Close()
	// Any 2xx is a successful submission: task APIs commonly answer 201 Created
	// or 202 Accepted, and parseSubmitResponse receives the exact status code.
	if resp.StatusCode/100 != 2 {
		responseBody, _ := io.ReadAll(resp.Body)
		return nil, service.TaskErrorWrapper(fmt.Errorf("%s", string(responseBody)), "fail_to_fetch_task", resp.StatusCode, common.UpstreamAddresses(c)...)
	}

	// 10. Parse only. The controller presents the response after the durable
	// task barrier and billing settlement.
	parsed, taskErr := adaptor.ParseResponse(c, resp, info)
	if taskErr != nil {
		return nil, taskErr
	}
	if parsed == nil {
		return nil, service.TaskErrorWrapperLocal(errors.New("task adaptor returned an empty response"), "plugin_submit_response_invalid", http.StatusBadGateway)
	}

	// 11. 提交后计费调整：让适配器根据上游实际返回调整 OtherRatios
	//     通用视频按秒计费已按 unit_price×seconds×group_ratio 定稿，禁止再走 ratio 重算。
	finalQuota := info.PriceData.Quota
	if !videoPerSecondApplied {
		if parsed.Immediate != nil && parsed.Immediate.Status == model.TaskStatusFailure {
			finalQuota = 0
		} else if snap := info.TieredBillingSnapshot; snap != nil {
			if parsed.Immediate != nil && parsed.Immediate.Status == model.TaskStatusSuccess && len(parsed.Immediate.UsageFacts) > 0 {
				settlement, facts, err := service.EvaluateTaskCompletionUsage(snap, parsed.Immediate.UsageFacts)
				if err != nil {
					logger.LogWarn(c, common.LogText("task immediate usage settlement failed; retaining reserved quota: %v", err))
				} else {
					finalQuota = settlement.ActualQuotaAfterGroup
					snap.UsageFacts = facts
					snap.EstimatedTier = settlement.MatchedTier
					noteTaskQuotaClamp(info, settlement.Clamp)
				}
			}
		} else {
			if adjustedRatios := adaptor.AdjustBillingOnSubmit(info, parsed.TaskData); len(adjustedRatios) > 0 {
				if adjustedQuota, ok := recalcQuotaFromRatios(info, adjustedRatios); ok {
					// 基于调整后的 ratios 重新计算 quota
					finalQuota = adjustedQuota
					info.PriceData.ReplaceOtherRatios(adjustedRatios)
					info.PriceData.Quota = finalQuota
				}
			}
		}
	}

	info.PriceData.Quota = finalQuota

	_, adjustBillingOnComplete := adaptor.(channel.CompletionBillingAdaptor)
	return &TaskSubmitResult{
		UpstreamTaskID:          parsed.UpstreamTaskID,
		TaskData:                parsed.TaskData,
		ClientResponse:          parsed.ClientResponse,
		Platform:                platform,
		Quota:                   finalQuota,
		Immediate:               parsed.Immediate,
		PluginState:             parsed.PluginState,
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
	if !exist || !originTask.ResultRetrievable() {
		taskResp = service.TaskErrorWrapperLocal(errors.New("task_not_exist"), "task_not_exist", http.StatusBadRequest)
		return
	}

	isUnifiedVideoAPI := strings.HasPrefix(c.Request.RequestURI, "/v1/videos/")

	// Gemini/Vertex 支持实时查询：用户 fetch 时直接从上游拉取最新状态
	if realtimeResp := tryRealtimeFetch(originTask, isUnifiedVideoAPI); len(realtimeResp) > 0 {
		respBody = realtimeResp
		return
	}

	// OpenAI Video API 格式: 走各 adaptor 的 ConvertToOpenAIVideo。
	// darl fork: 本地统一视频平台由 Go adaptor 实现，插件平台由 jsplugin
	// adaptor 实现，均通过平台解析获取。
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
			var rendered map[string]any
			if err := common.Unmarshal(openAIVideoData, &rendered); err != nil || rendered == nil {
				taskResp = service.TaskErrorWrapperLocal(errors.New("invalid video response"), "convert_to_openai_video_failed", http.StatusInternalServerError)
				return
			}
			video := kitdto.NewVolcengineVideoTask()
			video.SetStatus(string(originTask.Status))
			if originTask.Status == model.TaskStatusSuccess {
				video.SetVideoURL(taskcommon.BuildProxyURL(originTask.TaskID))
			}
			rendered["status"] = video.Status
			_, cancellable := adaptor.(channel.TaskPluginCancellationAdaptor)
			if originTask.Status == model.TaskStatusFailure && originTask.FailReason == "cancelled by user" && (string(originTask.Platform) == "local-h3" || cancellable) {
				rendered["status"] = "cancelled"
			}
			delete(rendered, "content")
			if video.Content != nil {
				rendered["content"] = video.Content
			}
			respBody, err = common.Marshal(rendered)
			if err != nil {
				taskResp = service.TaskErrorWrapper(err, "convert_to_openai_video_failed", http.StatusInternalServerError)
			}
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
	if task.Status == model.TaskStatusSuccess && len(task.PrivateData.VideoObjects) > 0 {
		return nil
	}
	channelModel, err := model.GetChannelById(task.ChannelId, true)
	if err != nil {
		return nil
	}
	if channelModel.Type != constant.ChannelTypeVertexAi && channelModel.Type != constant.ChannelTypeGemini {
		return nil
	}

	baseURL := constant.GetChannelBaseURL(channelModel.Type)
	if channelModel.GetBaseURL() != "" {
		baseURL = channelModel.GetBaseURL()
	}
	proxy := channelModel.GetSetting().Proxy
	adaptor := GetTaskAdaptor(constant.TaskPlatform(strconv.Itoa(channelModel.Type)))
	if adaptor == nil {
		return nil
	}
	adaptor.Init(&relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
		ChannelType:     channelModel.Type,
		ChannelId:       channelModel.Id,
		ChannelBaseUrl:  baseURL,
		ApiKey:          channelModel.Key,
		ChannelSetting:  channelModel.GetSetting(),
		HeadersOverride: channelModel.GetHeaderOverride(),
	}})

	resp, err := adaptor.FetchTask(baseURL, channelModel.Key, task, proxy)
	if err != nil || resp == nil {
		return nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil
	}

	ti, err := adaptor.ParseTaskResult(task, resp, body)
	if err != nil || ti == nil {
		return nil
	}

	snap := task.Snapshot()
	status := model.TaskStatus(ti.Status)
	finished := status == model.TaskStatusSuccess || status == model.TaskStatusFailure
	if finished && snap.Status != model.TaskStatusSuccess && snap.Status != model.TaskStatusFailure {
		// Finishing a task settles or refunds it. Let the poller record the
		// final status, as it does for every other task, so that happens once.
		upstreamID := task.GetUpstreamTaskID()
		_ = service.UpdateVideoTasks(context.Background(), task.Platform,
			map[int][]string{task.ChannelId: {upstreamID}}, map[string]*model.Task{upstreamID: task})
	} else {
		// 将上游最新状态更新到 task
		if ti.Status != "" {
			task.Status = status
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
		Action:     constant.NormalizeTaskAction(task.Action),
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
			mediaURL, _ := service.ResolveStoredMediaURL(context.Background(), item.URL)
			detail.Request.Content = append(detail.Request.Content, dto.TaskRequestContentItemDto{
				Type: item.Type,
				Role: item.Role,
				Text: item.Text,
				URL:  mediaURL,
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
