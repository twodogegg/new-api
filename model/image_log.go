package model

import (
	"strings"

	"github.com/QuantumNous/new-api/common"
)

// ImageLog is the audit record for an OpenAI-compatible image generation or
// image edit request. Request and response payloads are retained separately
// from the general consume log because they can contain image-specific data.
type ImageLog struct {
	ID                int    `json:"id" gorm:"primaryKey"`
	UserId            int    `json:"user_id" gorm:"index:idx_image_logs_user_created,priority:1;index"`
	TokenId           int    `json:"token_id" gorm:"index"`
	ChannelId         int    `json:"channel_id" gorm:"index"`
	Username          string `json:"username" gorm:"index"`
	TokenName         string `json:"token_name"`
	ChannelName       string `json:"channel_name" gorm:"->"`
	ModelName         string `json:"model_name" gorm:"index"`
	Operation         string `json:"operation" gorm:"type:varchar(32);index"`
	Prompt            string `json:"prompt" gorm:"type:text"`
	RequestId         string `json:"request_id" gorm:"type:varchar(64);index"`
	UpstreamRequestId string `json:"upstream_request_id" gorm:"type:varchar(128);index"`
	RequestBody       string `json:"request_body" gorm:"type:text"`
	ResponseBody      string `json:"response_body" gorm:"type:text"`
	Images            string `json:"images" gorm:"type:text"`
	ReferenceImages   string `json:"reference_images" gorm:"type:text"`
	Status            string `json:"status" gorm:"type:varchar(16);index"`
	ErrorMessage      string `json:"error_message" gorm:"type:text"`
	Quota             int    `json:"quota"`
	UseTime           int    `json:"use_time"`
	CreatedAt         int64  `json:"created_at" gorm:"bigint;index:idx_image_logs_user_created,priority:2;index"`
}

type ImageLogQueryParams struct {
	ModelName         string
	Operation         string
	Status            string
	Prompt            string
	RequestID         string
	UpstreamRequestID string
	ChannelID         int
	StartTimestamp    int64
	EndTimestamp      int64
}

func GetImageLogs(userID *int, startIdx, num int, params ImageLogQueryParams) ([]*ImageLog, int64, error) {
	query := DB.Model(&ImageLog{})
	if userID != nil {
		query = query.Where("user_id = ?", *userID)
	}
	if params.ModelName != "" {
		query = query.Where("model_name = ?", params.ModelName)
	}
	if params.Operation != "" {
		query = query.Where("operation = ?", params.Operation)
	}
	if params.Status != "" {
		query = query.Where("status = ?", params.Status)
	}
	if params.Prompt != "" {
		pattern := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(params.Prompt)
		query = query.Where("prompt LIKE ? ESCAPE '!'", "%"+pattern+"%")
	}
	if params.RequestID != "" {
		query = query.Where("request_id = ?", params.RequestID)
	}
	if params.UpstreamRequestID != "" {
		query = query.Where("upstream_request_id = ?", params.UpstreamRequestID)
	}
	if params.ChannelID != 0 {
		query = query.Where("channel_id = ?", params.ChannelID)
	}
	if params.StartTimestamp != 0 {
		query = query.Where("created_at >= ?", params.StartTimestamp)
	}
	if params.EndTimestamp != 0 {
		query = query.Where("created_at <= ?", params.EndTimestamp)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var logs []*ImageLog
	if err := query.Order("created_at desc, id desc").Limit(num).Offset(startIdx).Find(&logs).Error; err != nil {
		return nil, 0, err
	}
	return logs, total, nil
}

func GetImageLog(userID *int, id int) (*ImageLog, bool, error) {
	query := DB.Where("id = ?", id)
	if userID != nil {
		query = query.Where("user_id = ?", *userID)
	}
	log := &ImageLog{}
	exists, err := RecordExist(query.First(log).Error)
	if err != nil || !exists {
		return nil, exists, err
	}
	return log, true, nil
}

func RecordImageLog(log *ImageLog) error {
	if log == nil {
		return nil
	}
	log.Prompt = strings.TrimSpace(log.Prompt)
	if log.CreatedAt == 0 {
		log.CreatedAt = common.GetTimestamp()
	}
	return DB.Create(log).Error
}
