package model

import (
	"fmt"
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
	// Denormalized entry counts of Images / ReferenceImages, written at record
	// time so list queries never need to read the source lists.
	ImageCount          int    `json:"image_count"`
	ReferenceImageCount int    `json:"reference_image_count"`
	Status              string `json:"status" gorm:"type:varchar(16);index"`
	ErrorMessage        string `json:"error_message" gorm:"type:text"`
	Quota               int    `json:"quota"`
	UseTime             int    `json:"use_time"`
	CreatedAt           int64  `json:"created_at" gorm:"bigint;index:idx_image_logs_user_created,priority:2;index"`
}

// ImageLogListItem is the lightweight projection returned by the image log
// list endpoint. Payload columns (request/response bodies, base64 image
// lists) are excluded so listing a page never transfers image data; images
// are rendered through the per-image endpoint using ImageCount.
type ImageLogListItem struct {
	ID                  int    `json:"id"`
	UserId              int    `json:"user_id"`
	TokenId             int    `json:"token_id"`
	ChannelId           int    `json:"channel_id"`
	Username            string `json:"username"`
	TokenName           string `json:"token_name"`
	ModelName           string `json:"model_name"`
	Operation           string `json:"operation"`
	Prompt              string `json:"prompt"`
	RequestId           string `json:"request_id"`
	UpstreamRequestId   string `json:"upstream_request_id"`
	Status              string `json:"status"`
	ErrorMessage        string `json:"error_message"`
	Quota               int    `json:"quota"`
	UseTime             int    `json:"use_time"`
	ImageCount          int    `json:"image_count"`
	ReferenceImageCount int    `json:"reference_image_count"`
	CreatedAt           int64  `json:"created_at"`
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

func GetImageLogs(userID *int, startIdx, num int, params ImageLogQueryParams) ([]*ImageLogListItem, int64, error) {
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
	var logs []*ImageLogListItem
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

// GetImageLogImage returns the index-th entry of the stored image list for a
// log. kind is either "output" (Images column) or "reference"
// (ReferenceImages column); new entries are COS object references and legacy
// entries may be data URLs or http(s) URLs. Only
// the requested payload column is read so serving one image never loads the
// whole row.
func GetImageLogImage(userID *int, id int, kind string, index int) (string, bool, error) {
	column := "images"
	if kind == "reference" {
		column = "reference_images"
	}
	query := DB.Model(&ImageLog{}).Where("id = ?", id)
	if userID != nil {
		query = query.Where("user_id = ?", *userID)
	}
	var stored []string
	if err := query.Limit(1).Pluck(column, &stored).Error; err != nil {
		return "", false, err
	}
	if len(stored) == 0 {
		return "", false, nil
	}
	// The column holds a JSON array of image URLs; pluck returned it raw.
	var entries []string
	if err := common.Unmarshal([]byte(stored[0]), &entries); err != nil {
		return "", false, nil
	}
	if index < 0 || index >= len(entries) {
		return "", false, nil
	}
	return entries[index], true, nil
}

func RecordImageLog(log *ImageLog) error {
	if log == nil {
		return nil
	}
	if common.PromptHistorySettingsInitialized && !common.PromptHistoryEnabled {
		// Image logs remain available for operational accounting, but their
		// request/response payloads must not become a prompt-history backdoor.
		log.Prompt = ""
		log.RequestBody = ""
		log.ResponseBody = ""
	}
	log.Prompt = strings.TrimSpace(log.Prompt)
	if log.CreatedAt == 0 {
		log.CreatedAt = common.GetTimestamp()
	}
	return DB.Create(log).Error
}

// UpdateImageSources publishes successfully archived outputs and references.
func (log *ImageLog) UpdateImageSources(images, references []string) error {
	imageBody, err := common.Marshal(images)
	if err != nil {
		return err
	}
	referenceBody, err := common.Marshal(references)
	if err != nil {
		return err
	}
	return DB.Model(&ImageLog{}).Where("id = ?", log.ID).Updates(map[string]any{
		"images":                string(imageBody),
		"reference_images":      string(referenceBody),
		"image_count":           len(images),
		"reference_image_count": len(references),
	}).Error
}

// BackfillImageLogImageCounts computes the denormalized image entry counts for
// rows written before those columns existed. Rows recorded by current code
// always carry counts >= 0, so the scan only matches legacy rows whose payload
// columns still hold data.
func BackfillImageLogImageCounts() error {
	var ids []int
	if err := DB.Model(&ImageLog{}).
		Where("(image_count IS NULL OR image_count < 1) AND (reference_image_count IS NULL OR reference_image_count < 1)").
		Where("(images IS NOT NULL AND images <> '' AND images <> '[]') OR (reference_images IS NOT NULL AND reference_images <> '' AND reference_images <> '[]')").
		Pluck("id", &ids).Error; err != nil {
		return err
	}
	for _, id := range ids {
		var row ImageLog
		if err := DB.Select("id", "images", "reference_images").Where("id = ?", id).First(&row).Error; err != nil {
			continue
		}
		var outputs, references []string
		_ = common.Unmarshal([]byte(row.Images), &outputs)
		_ = common.Unmarshal([]byte(row.ReferenceImages), &references)
		if len(outputs) == 0 && len(references) == 0 {
			continue
		}
		if err := DB.Model(&ImageLog{}).Where("id = ?", id).Updates(map[string]any{
			"image_count":           len(outputs),
			"reference_image_count": len(references),
		}).Error; err != nil {
			return err
		}
	}
	if len(ids) > 0 {
		common.SysLog(fmt.Sprintf("backfilled image counts for %d image log rows", len(ids)))
	}
	return nil
}
