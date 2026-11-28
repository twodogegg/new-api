package model

import (
	"bytes"
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	commonRelay "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"gorm.io/gorm"
)

type TaskStatus string

func (t TaskStatus) ToVideoStatus() string {
	var status string
	switch t {
	case TaskStatusNotStart, TaskStatusQueued, TaskStatusSubmitted:
		status = dto.VideoStatusQueued
	case TaskStatusInProgress:
		status = dto.VideoStatusInProgress
	case TaskStatusSuccess:
		status = dto.VideoStatusCompleted
	case TaskStatusFailure:
		status = dto.VideoStatusFailed
	default:
		status = dto.VideoStatusUnknown // Default fallback
	}
	return status
}

const (
	TaskStatusNotStart   TaskStatus = "NOT_START"
	TaskStatusSubmitted             = "SUBMITTED"
	TaskStatusQueued                = "QUEUED"
	TaskStatusInProgress            = "IN_PROGRESS"
	TaskStatusFailure               = "FAILURE"
	TaskStatusSuccess               = "SUCCESS"
	TaskStatusUnknown               = "UNKNOWN"
)

// TaskRefundLegacyCutoff separates tasks created before timeout refunds were
// introduced. Those legacy tasks are failed without an automatic refund.
const TaskRefundLegacyCutoff int64 = 1771718400 // 2026-02-22 00:00:00 UTC

type Task struct {
	ID         int64                 `json:"id" gorm:"primary_key;AUTO_INCREMENT"`
	CreatedAt  int64                 `json:"created_at" gorm:"index"`
	UpdatedAt  int64                 `json:"updated_at"`
	TaskID     string                `json:"task_id" gorm:"type:varchar(191);index"` // 第三方id，不一定有/ song id\ Task id
	Platform   constant.TaskPlatform `json:"platform" gorm:"type:varchar(30);index"` // 平台
	ModelName  string                `json:"model_name" gorm:"type:varchar(191);index"`
	Duration   int                   `json:"duration" gorm:"index"`
	UserId     int                   `json:"user_id" gorm:"index"`
	Group      string                `json:"group" gorm:"type:varchar(50)"` // 修正计费用
	ChannelId  int                   `json:"channel_id" gorm:"index"`
	TokenId    int                   `json:"-" gorm:"index;default:0"` // indexed API-key scope; legacy rows fall back to PrivateData.TokenId
	Quota      int                   `json:"quota"`
	Action     string                `json:"action" gorm:"type:varchar(40);index"` // 任务类型, song, lyrics, description-mode
	Status     TaskStatus            `json:"status" gorm:"type:varchar(20);index"` // 任务状态
	FailReason string                `json:"fail_reason"`
	SubmitTime int64                 `json:"submit_time" gorm:"index"`
	StartTime  int64                 `json:"start_time" gorm:"index"`
	FinishTime int64                 `json:"finish_time" gorm:"index"`
	Progress   string                `json:"progress" gorm:"type:varchar(20);index"`
	Properties Properties            `json:"properties" gorm:"type:json"`
	Username   string                `json:"username,omitempty" gorm:"-"`
	// 禁止返回给用户，内部可能包含key等隐私信息
	PrivateData TaskPrivateData `json:"-" gorm:"column:private_data;type:json"`
	Data        json.RawMessage `json:"data" gorm:"type:json"`
}

func (t *Task) SetData(data any) {
	b, _ := common.Marshal(data)
	t.Data = json.RawMessage(b)
}

func (t *Task) GetData(v any) error {
	return common.Unmarshal(t.Data, &v)
}

type Properties struct {
	Input             string `json:"input"`
	UpstreamModelName string `json:"upstream_model_name,omitempty"`
	OriginModelName   string `json:"origin_model_name,omitempty"`
}

func (m *Properties) Scan(val any) error {
	bytesValue := jsonScanBytes(val)
	if len(bytesValue) == 0 {
		*m = Properties{}
		return nil
	}
	return common.Unmarshal(bytesValue, m)
}

func (m Properties) Value() (driver.Value, error) {
	if m == (Properties{}) {
		return nil, nil
	}
	// 必须返回 string 而非 []byte:PG simple protocol 下 []byte 按 bytea 编码,
	// 写 json 列会触发 SQLSTATE 22P02。
	b, err := common.Marshal(m)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

type TaskPrivateData struct {
	Key            string            `json:"key,omitempty"`
	UpstreamTaskID string            `json:"upstream_task_id,omitempty"` // 上游真实 task ID
	ResultURL      string            `json:"result_url,omitempty"`       // 任务成功后的结果 URL（视频地址等）
	VideoObjects   map[string]string `json:"video_objects,omitempty"`    // artifact key -> COS object key
	// Execution records safe, immutable request provenance. It lives next to
	// other private task state so public task DTOs cannot expose it by accident.
	Execution *TaskExecutionSnapshot `json:"execution,omitempty"`
	// 计费上下文：用于异步退款/差额结算（轮询阶段读取）
	BillingSource  string              `json:"billing_source,omitempty"`  // "wallet" 或 "subscription"
	SubscriptionId int                 `json:"subscription_id,omitempty"` // 订阅 ID，用于订阅退款
	TokenId        int                 `json:"token_id,omitempty"`        // 令牌 ID，用于令牌额度退款
	NodeName       string              `json:"node_name,omitempty"`       // 发起任务的节点名，轮询结算阶段据此归属日志而非最后查询节点
	BillingContext *TaskBillingContext `json:"billing_context,omitempty"` // 计费参数快照（用于轮询阶段重新计算）
	// darl fork: video request snapshot for unified-video task diagnostics.
	VideoRequest       *VideoRequestSnapshot `json:"video_request,omitempty"`
	LastPollingError   string                `json:"last_polling_error,omitempty"`
	LastPollingErrorAt int64                 `json:"last_polling_error_at,omitempty"`
	// ResponsesBackground records that the openai_responses create request
	// asked for background:true. Every task is durable and survives client
	// disconnect regardless; this only echoes the protocol-level request
	// attribute back on retrieval snapshots.
	ResponsesBackground bool `json:"responses_background,omitempty"`
	// PluginState is plugin-owned cross-round data. Unlike Task.Data it is
	// only replaced when a hook explicitly returns state.
	PluginState json.RawMessage `json:"plugin_state,omitempty"`
	// PollFailures counts consecutive unrecognized or transient poll outcomes.
	PollFailures int `json:"poll_failures,omitempty"`
	// ResultDiscarded marks an immediate result delivered inline by openai_image
	// or a route with retainResult: false. Retrieval treats the task as missing.
	ResultDiscarded bool `json:"result_discarded,omitempty"`
	// CredentialAccount is the account of the plugin credential that
	// submitted the task, which polls the task and fetches its content.
	CredentialAccount string `json:"credential_account,omitempty"`
	// RequestPlugins is set when a request plugin instance may report the
	// task: the task reports once, at its final state.
	RequestPlugins *TaskRequestPlugins `json:"request_plugins,omitempty"`
}

// TaskRequestPlugins is what the report of a task needs from its
// submission. The request id and path are in Execution; the model, group,
// user, channel and token are on the task.
type TaskRequestPlugins struct {
	// Instances are the ids of the report instances that matched.
	Instances   []string `json:"instances"`
	Format      string   `json:"format"`
	ChannelType int      `json:"channel_type,omitempty"`
	Attempt     int      `json:"attempt,omitempty"`
	Username    string   `json:"username,omitempty"`
	TokenName   string   `json:"token_name,omitempty"`
	// StartedAt is when the submission started, in Unix milliseconds.
	StartedAt int64 `json:"started_at"`
	// Request is the client body as a report shows it, inline media
	// replaced by references; null when it is not JSON or too large.
	Request json.RawMessage           `json:"request,omitempty"`
	Media   []jsplugin.TransformMedia `json:"media,omitempty"`
	// Record is the submission's public record.
	Record []commonRelay.RequestPluginRecord `json:"record,omitempty"`
}

type VideoRequestSnapshot struct {
	Model              string                    `json:"model,omitempty"`
	Prompt             string                    `json:"prompt,omitempty"`
	Duration           int                       `json:"duration,omitempty"`
	Ratio              string                    `json:"ratio,omitempty"`
	AspectRatio        string                    `json:"aspect_ratio,omitempty"`
	Size               string                    `json:"size,omitempty"`
	Resolution         string                    `json:"resolution,omitempty"`
	GenerateAudio      *bool                     `json:"generate_audio,omitempty"`
	Watermark          *bool                     `json:"watermark,omitempty"`
	EnableContinuation *bool                     `json:"enable_continuation,omitempty"`
	LoraPreset         string                    `json:"lora_preset,omitempty"`
	LoraStrength       *float64                  `json:"lora_strength,omitempty"`
	Seed               *int                      `json:"seed,omitempty"`
	GuidanceScale      *float64                  `json:"guidance_scale,omitempty"`
	Content            []VideoRequestContentItem `json:"content,omitempty"`
}

// VideoRequestContentItem is the safe, normalized media input retained for an
// async video task. URLs are redacted before persistence so signed access
// tokens never become visible through the admin task log.
type VideoRequestContentItem struct {
	Type string `json:"type"`
	Role string `json:"role,omitempty"`
	Text string `json:"text,omitempty"`
	URL  string `json:"url,omitempty"`
}

// NewVideoRequestSnapshot retains the user-visible request fields needed to
// diagnose an async video task. It deliberately excludes arbitrary metadata
// and raw request bodies because those may contain credentials.
func NewVideoRequestSnapshot(modelName string, request commonRelay.TaskSubmitReq) *VideoRequestSnapshot {
	snapshot := &VideoRequestSnapshot{
		Model:              modelName,
		Duration:           request.DurationSeconds(),
		Ratio:              request.Ratio,
		AspectRatio:        request.AspectRatio,
		Size:               request.Size,
		Resolution:         request.Resolution,
		GenerateAudio:      copyBool(request.GenerateAudio),
		Watermark:          copyBool(request.Watermark),
		EnableContinuation: copyBool(request.EnableContinuation),
		LoraPreset:         request.LoraPreset,
		LoraStrength:       copyFloat64(request.LoraStrength),
		Seed:               copyInt(request.Seed),
		GuidanceScale:      copyFloat64(request.GuidanceScale),
	}
	if !common.PromptHistorySettingsInitialized || common.PromptHistoryEnabled {
		snapshot.Prompt = request.Prompt
	}

	for _, item := range request.VideoContent() {
		content := VideoRequestContentItem{
			Type: item.Type,
			Role: item.Role,
		}
		switch item.Type {
		case "text":
			if !common.PromptHistorySettingsInitialized || common.PromptHistoryEnabled {
				content.Text = item.Text
			}
		case "image_url":
			if item.ImageURL != nil {
				content.URL = redactSnapshotMediaURL(item.ImageURL.URL)
			}
		case "video_url":
			if item.VideoURL != nil {
				content.URL = redactSnapshotMediaURL(item.VideoURL.URL)
			}
		case "audio_url":
			if item.AudioURL != nil {
				content.URL = redactSnapshotMediaURL(item.AudioURL.URL)
			}
		}
		snapshot.Content = append(snapshot.Content, content)
	}

	return snapshot
}

// redactSnapshotMediaURL keeps http(s) URLs (with credentials masked) but
// replaces embedded base64 data URLs with a length placeholder. A single
// reference video as base64 can be tens of megabytes; persisting it inside
// tasks.private_data would bloat the main database with no diagnostic value.
func redactSnapshotMediaURL(rawURL string) string {
	if common.IsBase64ImagePayload(rawURL) || (len(rawURL) >= len("data:") && strings.EqualFold(rawURL[:len("data:")], "data:")) {
		return fmt.Sprintf("[base64 data omitted, %d chars]", len(rawURL))
	}
	return commonRelay.SanitizeURLForLog(rawURL)
}

func copyBool(value *bool) *bool {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func copyInt(value *int) *int {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func copyFloat64(value *float64) *float64 {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

type TaskExecutionSnapshot struct {
	RequestID   string              `json:"request_id,omitempty"`
	RequestPath string              `json:"request_path,omitempty"`
	TaskPlugin  *TaskPluginSnapshot `json:"task_plugin,omitempty"`
}

// TaskPluginSnapshot contains credential-free identity only. Plugin source,
// request/response payloads, and channel secrets must never be added here.
type TaskPluginSnapshot struct {
	Key        string                    `json:"key"`
	Name       string                    `json:"name"`
	Version    string                    `json:"version"`
	Author     *TaskPluginAuthorSnapshot `json:"author,omitempty"`
	APIVersion int                       `json:"api_version"`
	Generation uint64                    `json:"generation"`
}

type TaskPluginAuthorSnapshot struct {
	Name string `json:"name"`
	URL  string `json:"url,omitempty"`
}

// TaskBillingContext 记录任务提交时的计费参数，以便轮询阶段可以重新计算额度。
type TaskBillingContext struct {
	ModelPrice      float64                      `json:"model_price,omitempty"`       // 模型单价
	GroupRatio      float64                      `json:"group_ratio,omitempty"`       // 分组倍率
	ModelRatio      float64                      `json:"model_ratio,omitempty"`       // 模型倍率
	OtherRatios     map[string]float64           `json:"other_ratios,omitempty"`      // 附加倍率（时长、分辨率等）
	OriginModelName string                       `json:"origin_model_name,omitempty"` // 模型名称，必须为OriginModelName
	PerCallBilling  bool                         `json:"per_call_billing,omitempty"`  // 按次计费：跳过轮询阶段的差额结算
	TieredSnapshot  *billingexpr.BillingSnapshot `json:"tiered_snapshot,omitempty"`
}

// ResultRetrievable reports whether retrieval surfaces (native query routes,
// protocol retrieve endpoints, artifact projection) may serve this task.
func (t *Task) ResultRetrievable() bool {
	return !t.PrivateData.ResultDiscarded
}

// GetUpstreamTaskID 获取上游真实 task ID（用于与 provider 通信）
// 旧数据没有 UpstreamTaskID 时，TaskID 本身就是上游 ID
func (t *Task) GetUpstreamTaskID() string {
	if t.PrivateData.UpstreamTaskID != "" {
		return t.PrivateData.UpstreamTaskID
	}
	return t.TaskID
}

// GetResultURL 获取任务结果 URL（视频地址等）
// 新数据存在 PrivateData.ResultURL 中；旧数据回退到 FailReason（历史兼容）
func (t *Task) GetResultURL() string {
	if t.PrivateData.ResultURL != "" {
		return t.PrivateData.ResultURL
	}
	return t.FailReason
}

// GenerateTaskID 生成对外暴露的 task_xxxx 格式 ID
func GenerateTaskID() string {
	key, _ := common.GenerateRandomCharsKey(32)
	return "task_" + key
}

func (p *TaskPrivateData) Scan(val any) error {
	bytesValue := jsonScanBytes(val)
	if len(bytesValue) == 0 {
		return nil
	}
	return common.Unmarshal(bytesValue, p)
}

func (p TaskPrivateData) Value() (driver.Value, error) {
	if p.ResultDiscarded {
		// A plugin can return the inline image itself as the result URL.
		// The submit presenter and report still have the in-memory result.
		p.ResultURL = ""
	}
	if p.Key == "" && p.UpstreamTaskID == "" && p.ResultURL == "" &&
		p.Execution == nil && p.BillingSource == "" && p.SubscriptionId == 0 &&
		p.TokenId == 0 && p.NodeName == "" && p.BillingContext == nil &&
		!p.ResponsesBackground && len(p.PluginState) == 0 && p.PollFailures == 0 &&
		!p.ResultDiscarded && p.RequestPlugins == nil && len(p.VideoObjects) == 0 && p.VideoRequest == nil {
		return nil, nil
	}
	// 同 Properties.Value:string 避免 PG simple protocol 的 bytea 编码。
	b, err := common.Marshal(p)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// SyncTaskQueryParams 用于包含所有搜索条件的结构体，可以根据需求添加更多字段
type SyncTaskQueryParams struct {
	Platform       constant.TaskPlatform
	ChannelID      string
	TaskID         string
	ModelName      string
	Duration       int
	UserID         string
	Action         string
	Status         string
	StartTimestamp int64
	EndTimestamp   int64
	UserIDs        []int
	RecordFilter   *RequestRecordFilter
}

func InitTask(platform constant.TaskPlatform, relayInfo *commonRelay.RelayInfo) *Task {
	properties := Properties{}
	privateData := TaskPrivateData{}
	if relayInfo != nil && relayInfo.ChannelMeta != nil {
		// A New API channel may rotate between several gateway tokens, so the
		// task keeps the key that submitted it and polls with the same identity.
		if relayInfo.ChannelMeta.ChannelType == constant.ChannelTypeGemini ||
			relayInfo.ChannelMeta.ChannelType == constant.ChannelTypeVertexAi ||
			relayInfo.ChannelMeta.ChannelType == constant.ChannelTypeOpenAI ||
			relayInfo.ChannelMeta.ChannelType == constant.ChannelTypeSora ||
			relayInfo.ChannelMeta.ChannelType == constant.ChannelTypeDoubaoVideo ||
			relayInfo.ChannelMeta.ChannelType == constant.ChannelTypeVolcEngine ||
			relayInfo.ChannelMeta.ChannelType == constant.ChannelTypeNewAPI ||
			// darl fork: local video channels keep the submitting key for polling.
			relayInfo.ChannelMeta.ChannelType == constant.ChannelTypeMAIToken ||
			relayInfo.ChannelMeta.ChannelType == constant.ChannelTypeNoToken ||
			relayInfo.ChannelMeta.ChannelType == constant.ChannelTypeVP ||
			relayInfo.ChannelMeta.ChannelType == constant.ChannelTypeMiniMax {
			privateData.Key = relayInfo.ChannelMeta.ApiKey
		}
		if relayInfo.ChannelMeta.ChannelType == constant.ChannelTypeTaskPlugin {
			if credential, ok := jsplugin.ParseCredential(relayInfo.ChannelMeta.ApiKey); ok {
				privateData.CredentialAccount = credential.AccountID
			}
		}
		if relayInfo.UpstreamModelName != "" {
			properties.UpstreamModelName = relayInfo.UpstreamModelName
		}
		if relayInfo.OriginModelName != "" {
			properties.OriginModelName = relayInfo.OriginModelName
		}
	}

	// 使用预生成的公开 ID（如果有），否则新生成
	taskID := ""
	if relayInfo.TaskRelayInfo != nil && relayInfo.TaskRelayInfo.PublicTaskID != "" {
		taskID = relayInfo.TaskRelayInfo.PublicTaskID
	} else {
		taskID = GenerateTaskID()
	}

	t := &Task{
		TaskID:      taskID,
		UserId:      relayInfo.UserId,
		TokenId:     relayInfo.TokenId,
		Group:       relayInfo.UsingGroup,
		SubmitTime:  time.Now().Unix(),
		Status:      TaskStatusNotStart,
		Progress:    "0%",
		ChannelId:   relayInfo.ChannelId,
		Platform:    platform,
		ModelName:   properties.OriginModelName,
		Properties:  properties,
		PrivateData: privateData,
	}
	return t
}

func applyTaskListFilters(query *gorm.DB, queryParams SyncTaskQueryParams) *gorm.DB {
	if queryParams.RecordFilter != nil {
		query = query.Where("EXISTS (?)", queryParams.RecordFilter.apply(DB.Model(&RequestRecord{}).Select("1")).Where("request_records.task_id = tasks.task_id AND request_records.user_id = tasks.user_id"))
	}
	// The task log answers "which tasks ran". Internal bookkeeping rows, such as
	// retired H3 asset uploads, only exist as lookup handles for a later video
	// task, so every listing and its matching count excludes them.
	query = query.Where("action NOT IN ?", constant.TaskLogHiddenActions)
	if queryParams.ModelName != "" {
		query = query.Where("LOWER(model_name) LIKE LOWER(?)", "%"+queryParams.ModelName+"%")
	}
	if queryParams.Duration > 0 {
		query = query.Where("duration = ?", queryParams.Duration)
	}
	return query
}

const taskListFieldsBackfillOption = "TaskListFieldsBackfillV1"

func BackfillTaskListFields() error {
	var count int64
	if err := DB.Model(&Option{}).Where(commonKeyCol+" = ?", taskListFieldsBackfillOption).Count(&count).Error; err != nil || count > 0 {
		return err
	}

	return DB.Transaction(func(tx *gorm.DB) error {
		var tasks []Task
		err := tx.Select("id", "model_name", "duration", "properties", "private_data").Order("id").FindInBatches(&tasks, 50, func(batchTx *gorm.DB, _ int) error {
			for _, task := range tasks {
				modelName := task.Properties.OriginModelName
				if modelName == "" {
					modelName = task.Properties.UpstreamModelName
				}
				duration := 0
				if task.PrivateData.VideoRequest != nil {
					duration = task.PrivateData.VideoRequest.Duration
				}
				if task.ModelName == modelName && task.Duration == duration {
					continue
				}
				if err := batchTx.Model(&Task{}).Where("id = ?", task.ID).Updates(map[string]any{
					"model_name": modelName,
					"duration":   duration,
				}).Error; err != nil {
					return err
				}
			}
			return nil
		}).Error
		if err != nil {
			return err
		}
		return tx.Create(&Option{Key: taskListFieldsBackfillOption, Value: "true"}).Error
	})
}

// getTokenTasks returns tasks owned by userId and issued with tokenId. New
// rows are matched through the indexed token_id column; rows created before
// that column existed are matched through PrivateData.TokenId after loading.
// The user filter is always applied so a token can never cross user boundaries.
func getTokenTasks(userId int, tokenId int, queryParams SyncTaskQueryParams) []*Task {
	if userId <= 0 || tokenId <= 0 {
		return nil
	}

	query := DB.Where("user_id = ?", userId).
		Where("(token_id = ? OR token_id = 0)", tokenId)
	query = applyTaskListFilters(query, queryParams)
	if queryParams.TaskID != "" {
		query = query.Where("task_id = ?", queryParams.TaskID)
	}
	if queryParams.Action != "" {
		query = query.Where("action = ?", queryParams.Action)
	}
	if queryParams.Status != "" {
		switch strings.ToLower(queryParams.Status) {
		case "queued":
			query = query.Where("status IN ?", []TaskStatus{TaskStatusQueued, TaskStatusSubmitted})
		case "processing":
			query = query.Where("status IN ?", []TaskStatus{TaskStatusNotStart, TaskStatusInProgress})
		case "succeeded":
			query = query.Where("status = ?", TaskStatusSuccess)
		case "failed":
			query = query.Where("status = ?", TaskStatusFailure)
		default:
			query = query.Where("status = ?", queryParams.Status)
		}
	}
	if queryParams.Platform != "" {
		query = query.Where("platform = ?", queryParams.Platform)
	}
	if queryParams.StartTimestamp != 0 {
		query = query.Where("submit_time >= ?", queryParams.StartTimestamp)
	}
	if queryParams.EndTimestamp != 0 {
		query = query.Where("submit_time <= ?", queryParams.EndTimestamp)
	}

	var candidates []*Task
	if err := query.Omit("channel_id").Order("id desc").Find(&candidates).Error; err != nil {
		return nil
	}

	tasks := make([]*Task, 0, len(candidates))
	for _, task := range candidates {
		if task.TokenId == tokenId || (task.TokenId == 0 && task.PrivateData.TokenId == tokenId) {
			tasks = append(tasks, task)
		}
	}
	return tasks
}

// TaskGetAllTokenTask returns a paginated task list for one API key.
func TaskGetAllTokenTask(userId int, tokenId int, startIdx int, num int, queryParams SyncTaskQueryParams) []*Task {
	tasks := getTokenTasks(userId, tokenId, queryParams)
	if startIdx < 0 {
		startIdx = 0
	}
	if num <= 0 || startIdx >= len(tasks) {
		return []*Task{}
	}
	end := startIdx + num
	if end > len(tasks) {
		end = len(tasks)
	}
	return tasks[startIdx:end]
}

// TaskCountAllTokenTask returns the number of tasks issued with one API key.
func TaskCountAllTokenTask(userId int, tokenId int, queryParams SyncTaskQueryParams) int64 {
	return int64(len(getTokenTasks(userId, tokenId, queryParams)))
}

func TaskGetAllUserTask(userId int, startIdx int, num int, queryParams SyncTaskQueryParams) []*Task {
	var tasks []*Task
	var err error

	// 初始化查询构建器
	query := DB.Where("user_id = ?", userId)
	query = applyTaskListFilters(query, queryParams)

	if queryParams.TaskID != "" {
		query = query.Where("task_id = ?", queryParams.TaskID)
	}
	if queryParams.Action != "" {
		query = query.Where("action = ?", queryParams.Action)
	}
	if queryParams.Status != "" {
		query = query.Where("status = ?", queryParams.Status)
	}
	if queryParams.Platform != "" {
		query = query.Where("platform = ?", queryParams.Platform)
	}
	if queryParams.StartTimestamp != 0 {
		// 假设您已将前端传来的时间戳转换为数据库所需的时间格式，并处理了时间戳的验证和解析
		query = query.Where("submit_time >= ?", queryParams.StartTimestamp)
	}
	if queryParams.EndTimestamp != 0 {
		query = query.Where("submit_time <= ?", queryParams.EndTimestamp)
	}

	// 获取数据
	// Task lists never render the persisted upstream snapshot; the dashboard
	// loads media through the artifacts endpoint instead.
	err = query.Omit("channel_id", "data").Order("id desc").Limit(num).Offset(startIdx).Find(&tasks).Error
	if err != nil {
		return nil
	}

	return tasks
}

func TaskGetAllTasks(startIdx int, num int, queryParams SyncTaskQueryParams) []*Task {
	var tasks []*Task
	var err error

	// 初始化查询构建器
	query := DB
	query = applyTaskListFilters(query, queryParams)

	// 添加过滤条件
	if queryParams.ChannelID != "" {
		query = query.Where("channel_id = ?", queryParams.ChannelID)
	}
	if queryParams.Platform != "" {
		query = query.Where("platform = ?", queryParams.Platform)
	}
	if queryParams.UserID != "" {
		query = query.Where("user_id = ?", queryParams.UserID)
	}
	if len(queryParams.UserIDs) != 0 {
		query = query.Where("user_id in (?)", queryParams.UserIDs)
	}
	if queryParams.TaskID != "" {
		query = query.Where("task_id = ?", queryParams.TaskID)
	}
	if queryParams.Action != "" {
		query = query.Where("action = ?", queryParams.Action)
	}
	if queryParams.Status != "" {
		query = query.Where("status = ?", queryParams.Status)
	}
	if queryParams.StartTimestamp != 0 {
		query = query.Where("submit_time >= ?", queryParams.StartTimestamp)
	}
	if queryParams.EndTimestamp != 0 {
		query = query.Where("submit_time <= ?", queryParams.EndTimestamp)
	}

	// 获取数据
	err = query.Omit("data").Order("id desc").Limit(num).Offset(startIdx).Find(&tasks).Error
	if err != nil {
		return nil
	}

	return tasks
}

func GetTimedOutUnfinishedTasks(cutoffUnix int64, limit int) []*Task {
	var tasks []*Task
	err := DB.Where("status NOT IN ?", []string{TaskStatusFailure, TaskStatusSuccess}).
		Where("submit_time < ?", cutoffUnix).
		Order("submit_time").
		Limit(limit).
		Find(&tasks).Error
	if err != nil {
		return nil
	}
	return tasks
}

func GetAllUnFinishSyncTasks(limit int) []*Task {
	var tasks []*Task
	var err error
	// Upstream progress can reach 100% before the task enters a terminal state.
	err = DB.Where("status != ?", TaskStatusFailure).Where("status != ?", TaskStatusSuccess).Limit(limit).Order("id").Find(&tasks).Error
	if err != nil {
		return nil
	}
	return tasks
}

// HasUnfinishedSyncTasks reports whether at least one async (Suno/video) task is
// still in progress. It is a cheap existence check (LIMIT 1) used to decide
// whether the async_task_poll system task needs to run; when no task is pending
// the scheduler skips creating a row entirely.
func HasUnfinishedSyncTasks() bool {
	var id int64
	err := DB.Model(&Task{}).
		Where("status != ?", TaskStatusFailure).
		Where("status != ?", TaskStatusSuccess).
		Limit(1).
		Pluck("id", &id).Error
	return err == nil && id != 0
}

func GetByOnlyTaskId(taskId string) (*Task, bool, error) {
	if taskId == "" {
		return nil, false, nil
	}
	var task *Task
	var err error
	err = DB.Where("task_id = ?", taskId).First(&task).Error
	exist, err := RecordExist(err)
	if err != nil {
		return nil, false, err
	}
	return task, exist, err
}

// GetUniqueByOnlyTaskId resolves a public task identifier only when exactly one
// row owns it. Historical task identifiers were not globally unique, so
// capability-based reads must fail closed instead of selecting an arbitrary
// tenant's row.
func GetUniqueByOnlyTaskId(taskId string) (*Task, bool, error) {
	if taskId == "" {
		return nil, false, nil
	}
	var tasks []*Task
	if err := DB.Where("task_id = ?", taskId).Order("id").Limit(2).Find(&tasks).Error; err != nil {
		return nil, false, err
	}
	if len(tasks) != 1 {
		return nil, false, nil
	}
	return tasks[0], true, nil
}

func GetByTaskId(userId int, taskId string) (*Task, bool, error) {
	if taskId == "" {
		return nil, false, nil
	}
	var task Task
	err := DB.Where("user_id = ? and task_id = ?", userId, taskId).
		First(&task).Error
	exist, err := RecordExist(err)
	if err != nil {
		return nil, false, err
	}
	if !exist {
		return nil, false, nil
	}
	return &task, true, nil
}

func GetTaskByPublicTaskID(taskID string) (*Task, bool, error) {
	if taskID == "" {
		return nil, false, nil
	}
	var task Task
	err := DB.Where("task_id = ?", taskID).First(&task).Error
	exists, err := RecordExist(err)
	if err != nil {
		return nil, false, err
	}
	return &task, exists, nil
}

func GetTaskByID(id int64) (*Task, error) {
	if id <= 0 {
		return nil, errors.New("task id must be positive")
	}
	var task Task
	if err := DB.First(&task, id).Error; err != nil {
		return nil, err
	}
	return &task, nil
}

func GetByTaskIdsForPlatforms(userID int, platforms []constant.TaskPlatform, taskIDs []string) ([]*Task, error) {
	if len(platforms) == 0 || len(taskIDs) == 0 {
		return nil, nil
	}
	var tasks []*Task
	err := DB.
		Where("user_id = ? AND platform IN ? AND task_id IN ?", userID, platforms, taskIDs).
		Find(&tasks).Error
	if err != nil {
		return nil, err
	}
	return tasks, nil
}

// GetTaskForProtocolObservation reloads one public task through the ownership
// boundary used by long-lived plugin protocol observers. A missing task,
// foreign user, and wrong plugin platform are deliberately indistinguishable.
func GetTaskForProtocolObservation(ctx context.Context, userID int, platform constant.TaskPlatform, taskID string) (*Task, bool, error) {
	if taskID == "" {
		return nil, false, nil
	}
	var task Task
	err := DB.WithContext(ctx).
		Where("user_id = ? AND platform = ? AND task_id = ?", userID, platform, taskID).
		First(&task).Error
	exists, err := RecordExist(err)
	if err != nil || !exists {
		return nil, exists, err
	}
	return &task, true, nil
}

func (Task *Task) Insert() error {
	return Task.InsertWithContext(context.Background())
}

// InsertWithContext creates the row. omitColumns are left out of the INSERT
// (for example "data" when the submit route discards the upstream snapshot)
// while the in-memory task keeps its values for presentation.
func (Task *Task) InsertWithContext(ctx context.Context, omitColumns ...string) error {
	tx := DB.WithContext(ctx)
	if len(omitColumns) > 0 {
		tx = tx.Omit(omitColumns...)
	}
	return tx.Create(Task).Error
}

type taskSnapshot struct {
	Status             TaskStatus
	Progress           string
	StartTime          int64
	FinishTime         int64
	FailReason         string
	ResultURL          string
	LastPollingError   string
	LastPollingErrorAt int64
	Data               json.RawMessage
	PluginState        json.RawMessage
	PollFailures       int
}

func (s taskSnapshot) Equal(other taskSnapshot) bool {
	return s.Status == other.Status &&
		s.Progress == other.Progress &&
		s.StartTime == other.StartTime &&
		s.FinishTime == other.FinishTime &&
		s.FailReason == other.FailReason &&
		s.ResultURL == other.ResultURL &&
		s.LastPollingError == other.LastPollingError &&
		s.LastPollingErrorAt == other.LastPollingErrorAt &&
		bytes.Equal(s.Data, other.Data) &&
		bytes.Equal(s.PluginState, other.PluginState) &&
		s.PollFailures == other.PollFailures
}

func (t *Task) Snapshot() taskSnapshot {
	return taskSnapshot{
		Status:             t.Status,
		Progress:           t.Progress,
		StartTime:          t.StartTime,
		FinishTime:         t.FinishTime,
		FailReason:         t.FailReason,
		ResultURL:          t.PrivateData.ResultURL,
		LastPollingError:   t.PrivateData.LastPollingError,
		LastPollingErrorAt: t.PrivateData.LastPollingErrorAt,
		Data:               t.Data,
		PluginState:        t.PrivateData.PluginState,
		PollFailures:       t.PrivateData.PollFailures,
	}
}

func (Task *Task) Update() error {
	var err error
	err = DB.Save(Task).Error
	return err
}

func (t *Task) UpdateQuota() error {
	return DB.Model(t).Update("quota", t.Quota).Error
}

// UpdateVideoObjects merges archived outputs into the latest private state
// without overwriting status, result URLs, billing context, or plugin state.
func (t *Task) UpdateVideoObjects(videos map[string]string) error {
	var stored map[string]string
	err := DB.Transaction(func(tx *gorm.DB) error {
		var current Task
		if err := lockForUpdate(tx).Select("id", "private_data").First(&current, t.ID).Error; err != nil {
			return err
		}
		if len(videos) > 0 {
			if current.PrivateData.VideoObjects == nil {
				current.PrivateData.VideoObjects = make(map[string]string)
			}
			maps.Copy(current.PrivateData.VideoObjects, videos)
		}
		if err := tx.Model(&Task{}).Where("id = ?", t.ID).Update("private_data", current.PrivateData).Error; err != nil {
			return err
		}
		stored = current.PrivateData.VideoObjects
		return nil
	})
	if err == nil {
		t.PrivateData.VideoObjects = stored
	}
	return err
}

// UpdateWithStatus performs a conditional UPDATE guarded by fromStatus (CAS).
// Returns (true, nil) if this caller won the update, (false, nil) if
// another process already moved the task out of fromStatus. MySQL commonly
// reports changed rows rather than matched rows, so a same-value no-op update
// can also return false even when the status predicate still matched.
//
// Uses Model().Select("*").Updates() instead of Save() because GORM's Save
// falls back to INSERT ON CONFLICT when the WHERE-guarded UPDATE matches
// zero rows, which silently bypasses the CAS guard.
func (t *Task) UpdateWithStatus(fromStatus TaskStatus) (bool, error) {
	result := DB.Model(t).Where("status = ?", fromStatus).Select("*").Updates(t)
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected > 0, nil
}

// TaskBulkUpdateByID performs an unconditional bulk UPDATE by primary key IDs.
// WARNING: This function has NO CAS (Compare-And-Swap) guard — it will overwrite
// any concurrent status changes. DO NOT use in billing/quota lifecycle flows
// (e.g., timeout, success, failure transitions that trigger refunds or settlements).
// For status transitions that involve billing, use Task.UpdateWithStatus() instead.
func TaskBulkUpdateByID(ids []int64, params map[string]any) error {
	if len(ids) == 0 {
		return nil
	}
	return DB.Model(&Task{}).
		Where("id in (?)", ids).
		Updates(params).Error
}

type TaskQuotaUsage struct {
	Mode  string  `json:"mode"`
	Count float64 `json:"count"`
}

// TaskCountAllTasks returns total tasks that match the given query params (admin usage)
func TaskCountAllTasks(queryParams SyncTaskQueryParams) int64 {
	var total int64
	query := DB.Model(&Task{})
	query = applyTaskListFilters(query, queryParams)
	if queryParams.ChannelID != "" {
		query = query.Where("channel_id = ?", queryParams.ChannelID)
	}
	if queryParams.Platform != "" {
		query = query.Where("platform = ?", queryParams.Platform)
	}
	if queryParams.UserID != "" {
		query = query.Where("user_id = ?", queryParams.UserID)
	}
	if len(queryParams.UserIDs) != 0 {
		query = query.Where("user_id in (?)", queryParams.UserIDs)
	}
	if queryParams.TaskID != "" {
		query = query.Where("task_id = ?", queryParams.TaskID)
	}
	if queryParams.Action != "" {
		query = query.Where("action = ?", queryParams.Action)
	}
	if queryParams.Status != "" {
		query = query.Where("status = ?", queryParams.Status)
	}
	if queryParams.StartTimestamp != 0 {
		query = query.Where("submit_time >= ?", queryParams.StartTimestamp)
	}
	if queryParams.EndTimestamp != 0 {
		query = query.Where("submit_time <= ?", queryParams.EndTimestamp)
	}
	_ = query.Count(&total).Error
	return total
}

// TaskCountAllUserTask returns total tasks for given user
func TaskCountAllUserTask(userId int, queryParams SyncTaskQueryParams) int64 {
	var total int64
	query := DB.Model(&Task{}).Where("user_id = ?", userId)
	query = applyTaskListFilters(query, queryParams)
	if queryParams.TaskID != "" {
		query = query.Where("task_id = ?", queryParams.TaskID)
	}
	if queryParams.Action != "" {
		query = query.Where("action = ?", queryParams.Action)
	}
	if queryParams.Status != "" {
		query = query.Where("status = ?", queryParams.Status)
	}
	if queryParams.Platform != "" {
		query = query.Where("platform = ?", queryParams.Platform)
	}
	if queryParams.StartTimestamp != 0 {
		query = query.Where("submit_time >= ?", queryParams.StartTimestamp)
	}
	if queryParams.EndTimestamp != 0 {
		query = query.Where("submit_time <= ?", queryParams.EndTimestamp)
	}
	_ = query.Count(&total).Error
	return total
}
func (t *Task) ToOpenAIVideo() *dto.OpenAIVideo {
	openAIVideo := dto.NewOpenAIVideo()
	openAIVideo.ID = t.TaskID
	openAIVideo.Status = t.Status.ToVideoStatus()
	openAIVideo.Model = t.Properties.OriginModelName
	openAIVideo.SetProgressStr(t.Progress)
	openAIVideo.CreatedAt = t.CreatedAt
	if t.Status == TaskStatusSuccess {
		if t.FinishTime != 0 {
			openAIVideo.CompletedAt = t.FinishTime
		} else {
			openAIVideo.CompletedAt = t.UpdatedAt
		}
	}
	return openAIVideo
}
