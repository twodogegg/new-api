package dto

import "strings"

const (
	VolcengineVideoStatusQueued     = "queued"
	VolcengineVideoStatusProcessing = "processing"
	VolcengineVideoStatusSucceeded  = "succeeded"
	VolcengineVideoStatusFailed     = "failed"
)

type VolcengineVideoTask struct {
	ID       string                      `json:"id"`
	Status   string                      `json:"status"`
	Progress string                      `json:"progress,omitempty"`
	Content  *VolcengineVideoTaskContent `json:"content,omitempty"`
	Error    *VolcengineVideoError       `json:"error,omitempty"`
}

type VolcengineVideoTaskContent struct {
	VideoURL string `json:"video_url"`
}

type VolcengineVideoError struct {
	Message string `json:"message"`
	Code    string `json:"code,omitempty"`
}

func NewVolcengineVideoTask() *VolcengineVideoTask {
	return &VolcengineVideoTask{Status: VolcengineVideoStatusQueued}
}

func (v *VolcengineVideoTask) SetStatus(internalStatus string) {
	switch strings.ToUpper(internalStatus) {
	case "SUBMITTED", "QUEUED", "NOT_START":
		v.Status = VolcengineVideoStatusQueued
	case "IN_PROGRESS", "PROCESSING", "RUNNING":
		v.Status = VolcengineVideoStatusProcessing
	case "SUCCESS", "SUCCEEDED", "COMPLETED":
		v.Status = VolcengineVideoStatusSucceeded
	case "FAILURE", "FAILED", "CANCELLED", "CANCELED":
		v.Status = VolcengineVideoStatusFailed
	default:
		v.Status = VolcengineVideoStatusProcessing
	}
}

func (v *VolcengineVideoTask) SetVideoURL(videoURL string) {
	if videoURL == "" {
		return
	}
	v.Content = &VolcengineVideoTaskContent{VideoURL: videoURL}
}
