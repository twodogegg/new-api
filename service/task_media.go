package service

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relay/channel/task/taskcommon"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

type taskVideoArtifactProvider interface {
	ListArtifacts(task *model.Task) ([]types.TaskArtifact, error)
	BuildContentRequest(ctx context.Context, task *model.Task, artifactKey string, request types.TaskArtifactClientRequest) (*types.TaskContentRequest, error)
}

const TaskVideoRequestSnapshotKey = "task_video_request_snapshot"

func IsVideoTaskAction(action string) bool {
	switch constant.NormalizeTaskAction(action) {
	case constant.TaskActionImageToVideo, constant.TaskActionTextToVideo,
		constant.TaskActionFirstTailToVideo, constant.TaskActionReferenceToVideo, constant.TaskActionRemix,
		constant.TaskActionContinuation, constant.TaskActionSecondSampling, "video_generation", "video_edit", "video_extension":
		return true
	default:
		return false
	}
}

// GetVideoRequestForArchive also accepts the plugin decoder's request map.
// File references stay symbolic here; archival reads the reusable multipart
// body after submission without changing the provider's input or billing.
func GetVideoRequestForArchive(c *gin.Context) (relaycommon.TaskSubmitReq, error) {
	if request, err := relaycommon.GetTaskRequest(c); err == nil {
		return request, nil
	}
	value, _ := c.Get("task_request")
	fields, ok := value.(map[string]any)
	if !ok {
		return relaycommon.TaskSubmitReq{}, fmt.Errorf("video request is unavailable")
	}
	fields = maps.Clone(fields)
	if seconds := fields["seconds"]; seconds != nil {
		fields["seconds"] = common.Interface2String(seconds)
	}
	if fields["reference_audios"] == nil {
		fields["reference_audios"] = fields["reference_audio"]
	}
	if fields["video"] == nil {
		fields["video"] = fields["reference_video"]
	}
	if ref, ok := fields["fileRef"].(string); ok {
		switch fields["mediaType"] {
		case "image":
			fields["image"] = "multipart-ref://" + ref
		case "video":
			fields["video"] = "multipart-ref://" + ref
		case "audio":
			fields["reference_audios"] = []string{"multipart-ref://" + ref}
		}
	}
	// Native plugin routes can retain the public content array or vendor input
	// inside metadata. Read those media fields for archival without rewriting
	// the decoder's original request used by forwarding and settlement.
	if metadata, ok := fields["metadata"].(map[string]any); ok {
		if fields["content"] == nil {
			fields["content"] = metadata["content"]
		}
		if input, ok := metadata["input"].(map[string]any); ok {
			for _, field := range []string{"image", "images", "first_frame_url", "last_frame_url", "reference_images", "reference_videos", "reference_audios", "video", "video_url"} {
				if fields[field] == nil {
					fields[field] = input[field]
				}
			}
			if fields["image"] == nil {
				fields["image"] = input["img_url"]
			}
		}
	}
	if fields["video"] == nil {
		fields["video"] = fields["video_url"]
	}
	for _, field := range []string{"image", "input_reference", "images", "first_frame_url", "last_frame_url", "reference_images", "reference_videos", "reference_audios", "video"} {
		values, array := fields[field].([]any)
		if !array {
			values = []any{fields[field]}
		}
		var sources []string
		for _, value := range values {
			if source, ok := value.(string); ok {
				sources = append(sources, source)
			} else if file, ok := value.(map[string]any); ok {
				if ref, ok := file["__fileRef"].(string); ok {
					sources = append(sources, "multipart-ref://"+ref)
				} else if source, ok := file["url"].(string); ok {
					sources = append(sources, source)
				}
			}
		}
		if len(sources) == 0 {
			continue
		}
		if field == "images" || strings.HasPrefix(field, "reference_") {
			fields[field] = sources
		} else {
			fields[field] = sources[0]
		}
	}
	body, err := common.Marshal(fields)
	if err != nil {
		return relaycommon.TaskSubmitReq{}, err
	}
	var request relaycommon.TaskSubmitReq
	err = common.Unmarshal(body, &request)
	return request, err
}

// PrepareTaskVideoReferences archives inputs before upstream submission. The
// immutable snapshot is included in the first task insert, so concurrent
// polling cannot overwrite it with an older submission snapshot.
func PrepareTaskVideoReferences(c *gin.Context, info *relaycommon.RelayInfo) {
	if !IsVideoTaskAction(info.Action) || !system_setting.GetCOSStorageSetting().Enabled {
		return
	}
	if _, prepared := c.Get(TaskVideoRequestSnapshotKey); prepared {
		return
	}
	request, err := GetVideoRequestForArchive(c)
	if err != nil {
		return
	}
	ctx := c.Request.Context()
	snapshot := model.NewVideoRequestSnapshot(info.OriginModelName, request)
	storage, err := NewCOSStorage()
	if err != nil {
		logger.LogWarn(ctx, common.LogText("failed to initialize COS task-media storage: %s", common.MaskSensitiveInfo(err.Error())))
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	var form *multipart.Form
	defer func() {
		if form != nil {
			form.RemoveAll()
		}
	}()
	for i, item := range request.VideoContent() {
		var source, mediaType string
		switch item.Type {
		case "image_url":
			if item.ImageURL != nil {
				source, mediaType = item.ImageURL.URL, "image"
			}
		case "video_url":
			if item.VideoURL != nil {
				source, mediaType = item.VideoURL.URL, "video"
			}
		case "audio_url":
			if item.AudioURL != nil {
				source, mediaType = item.AudioURL.URL, "audio"
			}
		}
		if source == "" {
			continue
		}
		if ref, multipartSource := strings.CutPrefix(source, "multipart-ref://"); multipartSource {
			if form == nil {
				form, err = common.ParseMultipartFormReusable(c)
				if err != nil {
					logger.LogWarn(ctx, common.LogText("failed to read video media references: %s", err.Error()))
					break
				}
			}
			field, index, valid := jsplugin.ParseFileReference(ref)
			if !valid || index >= len(form.File[field]) {
				continue
			}
			header := form.File[field][index]
			file, err := header.Open()
			if err != nil {
				continue
			}
			key, uploadErr := storage.UploadMediaContent(ctx, file, header.Header.Get("Content-Type"), mediaType)
			file.Close()
			if uploadErr != nil {
				logger.LogWarn(ctx, common.LogText("failed to archive video reference to COS: %s", common.MaskSensitiveInfo(uploadErr.Error())))
				continue
			}
			snapshot.Content[i].URL = COSObjectKeyReferencePrefix + key
			continue
		}
		if strings.HasPrefix(source, "file_") {
			file, found, err := model.GetUploadedFile(info.UserId, source)
			if err == nil && found {
				if strings.HasPrefix(file.ObjectKey, LocalUploadPrefix) {
					if fileURL, err := LocalUploadURL(file.ObjectKey); err == nil {
						snapshot.Content[i].URL = fileURL
					}
				} else {
					snapshot.Content[i].URL = COSObjectKeyReferencePrefix + file.ObjectKey
				}
			}
			continue
		}
		if mediaType == "image" && common.IsBase64ImagePayload(source) && !strings.HasPrefix(source, "data:") {
			source = "data:image/png;base64," + source
		}
		key, err := storage.UploadMedia(ctx, source, mediaType)
		if err != nil {
			logger.LogWarn(ctx, common.LogText("failed to archive video reference to COS: %s", common.MaskSensitiveInfo(err.Error())))
			continue
		}
		snapshot.Content[i].URL = COSObjectKeyReferencePrefix + key
	}
	c.Set(TaskVideoRequestSnapshotKey, snapshot)
}

// ArchiveTaskVideoResult is called by the terminal-status CAS winner, after
// settlement. Archival failures leave the successful task and billing intact.
func ArchiveTaskVideoResult(ctx context.Context, adaptor TaskPollingAdaptor, task *model.Task, result *relaycommon.TaskInfo) {
	if task == nil || result == nil || task.Status != model.TaskStatusSuccess ||
		!task.ResultRetrievable() || !IsVideoTaskAction(task.Action) || !system_setting.GetCOSStorageSetting().Enabled {
		return
	}
	storage, err := NewCOSStorage()
	if err != nil {
		logger.LogWarn(ctx, common.LogText("failed to initialize COS task-media storage: %s", common.MaskSensitiveInfo(err.Error())))
		return
	}
	ch, err := model.CacheGetChannel(task.ChannelId)
	if err != nil {
		logger.LogWarn(ctx, common.LogText("failed to load task %s channel for COS archival: %s", task.TaskID, err.Error()))
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	artifacts := []types.TaskArtifact{{Key: "video", Type: "video"}}
	provider, hasProvider := adaptor.(taskVideoArtifactProvider)
	if hasProvider {
		projected, projectErr := provider.ListArtifacts(task)
		if projectErr == nil && len(projected) > 0 {
			artifacts = projected
		}
	}
	videos := make(map[string]string)
	for _, artifact := range artifacts {
		if artifact.Type != "video" || task.PrivateData.VideoObjects[artifact.Key] != "" {
			continue
		}
		var descriptor *types.TaskContentRequest
		if hasProvider {
			descriptor, err = provider.BuildContentRequest(ctx, task, artifact.Key, types.TaskArtifactClientRequest{Method: http.MethodGet})
		}
		if descriptor == nil {
			source := result.Url
			if source == "" {
				source = result.RemoteUrl
			}
			if source == taskcommon.BuildProxyURL(task.TaskID) {
				source = ""
			}
			descriptor = &types.TaskContentRequest{URL: source, Method: http.MethodGet, Credentialless: true}
			if ch.Type == constant.ChannelTypeMAIToken || ch.Type == constant.ChannelTypeVP ||
				ch.Type == constant.ChannelTypeOpenAI || ch.Type == constant.ChannelTypeSora ||
				(ch.Type == constant.ChannelTypeMiniMax && task.Platform == constant.TaskPlatformMiniMaxV2) {
				baseURL := ch.GetBaseURL()
				if baseURL == "" {
					baseURL = constant.GetChannelBaseURL(ch.Type)
				}
				key := task.PrivateData.Key
				if key == "" {
					key = ch.Key
				}
				descriptor.URL = strings.TrimRight(baseURL, "/") + "/v1/videos/" + url.PathEscape(task.GetUpstreamTaskID()) + "/content"
				descriptor.Headers = map[string]string{"Authorization": "Bearer " + key}
				descriptor.Credentialless = false
			}
		}
		key, uploadErr := storage.uploadTaskVideo(ctx, ch, descriptor)
		if uploadErr != nil {
			logger.LogWarn(ctx, common.LogText("failed to archive task %s video to COS: %s", task.TaskID, common.MaskSensitiveInfo(uploadErr.Error())))
			continue
		}
		videos[artifact.Key] = key
	}
	if len(videos) > 0 {
		if err := task.UpdateVideoObjects(videos); err != nil {
			logger.LogWarn(ctx, common.LogText("failed to save task %s COS videos: %s", task.TaskID, err.Error()))
		}
	}
}

func (storage *COSStorage) uploadTaskVideo(ctx context.Context, ch *model.Channel, descriptor *types.TaskContentRequest) (string, error) {
	if descriptor.Credentialless || strings.HasPrefix(descriptor.URL, "data:") {
		return storage.UploadMedia(ctx, descriptor.URL, "video")
	}
	// Credentialed descriptors come from the existing provider hook (which
	// enforces its allowed hosts), or an administrator-configured channel URL.
	// Never carry those headers to a redirected download host.
	req, err := http.NewRequestWithContext(ctx, descriptor.Method, descriptor.URL, bytes.NewReader(descriptor.Body))
	if err != nil {
		return "", err
	}
	for name, value := range descriptor.Headers {
		req.Header.Set(name, value)
	}
	client, err := GetHttpClientWithProxySettings(ch.GetSetting().Proxy, ch.GetSetting())
	if err != nil {
		return "", err
	}
	downloadClient := *client
	downloadClient.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return fmt.Errorf("too many media redirects")
		}
		if next.URL.Scheme != req.URL.Scheme || next.URL.Host != req.URL.Host {
			return http.ErrUseLastResponse
		}
		return nil
	}
	resp, err := downloadClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		location, err := resp.Location()
		if err != nil {
			return "", err
		}
		return storage.UploadMedia(ctx, location.String(), "video")
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("video download returned HTTP %d", resp.StatusCode)
	}
	return storage.UploadMediaContent(ctx, resp.Body, resp.Header.Get("Content-Type"), "video")
}
