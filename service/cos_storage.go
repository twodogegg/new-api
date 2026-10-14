package service

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/setting/system_setting"
	cos "github.com/tencentyun/cos-go-sdk-v5"
)

var ErrCOSStorageNotConfigured = errors.New("腾讯云 COS 素材存储未配置或未启用")

// COSObjectKeyReferencePrefix identifies a stored object key. Resolve it to a
// fresh URL when serving media rather than persisting an expiring signature.
const COSObjectKeyReferencePrefix = "cos-object://"

type cosObjectClient interface {
	Put(context.Context, string, io.Reader, string, int64) error
	Delete(context.Context, string) error
	PresignedGetURL(context.Context, string, time.Duration) (string, error)
}

type cosLifecycleClient interface {
	GetLifecycle(context.Context) (*cos.BucketGetLifecycleResult, error)
	PutLifecycle(context.Context, *cos.BucketPutLifecycleOptions) error
}

// COSStorage stores platform-managed media and creates a URL that video
// providers can retrieve directly.
type COSStorage struct {
	setting system_setting.COSStorageSetting
	client  cosObjectClient
}

type tencentCOSObjectClient struct {
	client *cos.Client
}

func NewCOSStorage() (*COSStorage, error) {
	setting := system_setting.GetCOSStorageSetting()
	if !setting.Enabled {
		return nil, ErrCOSStorageNotConfigured
	}
	if err := system_setting.ValidateCOSStorageSetting(setting); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCOSStorageNotConfigured, err)
	}

	bucketURL, err := url.Parse(fmt.Sprintf("https://%s.cos.%s.myqcloud.com", setting.Bucket, setting.Region))
	if err != nil {
		return nil, fmt.Errorf("构建 COS 存储桶地址失败: %w", err)
	}
	client := cos.NewClient(&cos.BaseURL{BucketURL: bucketURL}, &http.Client{
		Timeout: 2 * time.Minute,
		Transport: &cos.AuthorizationTransport{
			SecretID:  setting.SecretID,
			SecretKey: setting.SecretKey,
		},
	})
	return &COSStorage{
		setting: setting,
		client:  &tencentCOSObjectClient{client: client},
	}, nil
}

func (storage *COSStorage) Upload(ctx context.Context, fileID, filename, contentType string, content io.Reader, bytes int64) (string, error) {
	if storage == nil || storage.client == nil {
		return "", ErrCOSStorageNotConfigured
	}
	objectKey := storage.objectKey(fileID, filename)
	if err := storage.client.Put(ctx, objectKey, content, contentType, bytes); err != nil {
		return "", err
	}
	return objectKey, nil
}

// UploadImage archives image outputs and references under the platform prefix.
func (storage *COSStorage) UploadImage(ctx context.Context, source string) (string, error) {
	return storage.UploadMedia(ctx, source, "image")
}

// UploadMedia accepts a data URL or a credentialless HTTP URL. Large media is
// spooled to a temporary file so video archival does not buffer another copy.
func (storage *COSStorage) UploadMedia(ctx context.Context, source, mediaType string) (string, error) {
	if inline, ok := strings.CutPrefix(source, "data:"); ok {
		contentType, payload, ok := strings.Cut(inline, ";base64,")
		if !ok || !strings.HasPrefix(contentType, mediaType+"/") {
			return "", errors.New("invalid media data URL")
		}
		encoding := base64.StdEncoding
		if len(payload)%4 != 0 {
			encoding = base64.RawStdEncoding
		}
		return storage.UploadMediaContent(ctx, base64.NewDecoder(encoding, strings.NewReader(payload)), contentType, mediaType)
	}
	if err := ValidateSSRFProtectedFetchURL(source); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return "", err
	}
	resp, err := GetSSRFProtectedHTTPClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("media download returned HTTP %d", resp.StatusCode)
	}
	return storage.UploadMediaContent(ctx, resp.Body, resp.Header.Get("Content-Type"), mediaType)
}

// UploadMediaContent bounds downloaded bytes and removes the temporary file
// after COS finishes reading it, including on failed downloads or uploads.
func (storage *COSStorage) UploadMediaContent(ctx context.Context, content io.Reader, contentType, mediaType string) (string, error) {
	maxBytes := int64(constant.MaxFileDownloadMB) << 20
	if maxBytes <= 0 {
		maxBytes = 64 << 20
	}
	file, err := os.CreateTemp("", "new-api-media-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	size, err := io.Copy(file, io.LimitReader(content, maxBytes+1))
	if err != nil {
		return "", err
	}
	if size == 0 || size > maxBytes {
		return "", errors.New("media is empty or exceeds the download size limit")
	}
	var header [512]byte
	headerSize, err := file.ReadAt(header[:], 0)
	if err != nil && err != io.EOF {
		return "", err
	}
	if detected := http.DetectContentType(header[:headerSize]); strings.HasPrefix(detected, mediaType+"/") {
		contentType = detected
	}
	contentType, _, err = mime.ParseMediaType(contentType)
	if err != nil || !strings.HasPrefix(contentType, mediaType+"/") {
		return "", fmt.Errorf("media content is not %s", mediaType)
	}
	extension := ""
	switch contentType {
	case "image/png":
		extension = ".png"
	case "image/jpeg":
		extension = ".jpg"
	case "image/webp":
		extension = ".webp"
	case "image/gif":
		extension = ".gif"
	case "image/avif":
		extension = ".avif"
	case "video/mp4":
		extension = ".mp4"
	case "video/webm":
		extension = ".webm"
	case "video/quicktime":
		extension = ".mov"
	case "audio/mpeg":
		extension = ".mp3"
	case "audio/wav", "audio/x-wav", "audio/wave":
		extension = ".wav"
	default:
		if extensions, _ := mime.ExtensionsByType(contentType); len(extensions) > 0 {
			extension = extensions[0]
		}
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	return storage.Upload(ctx, mediaType+"_"+common.GetUUID(), mediaType+extension, contentType, file, size)
}

func (storage *COSStorage) URL(ctx context.Context, objectKey string) (string, error) {
	if storage == nil || storage.client == nil {
		return "", ErrCOSStorageNotConfigured
	}
	if storage.setting.PublicBaseURL != "" {
		publicURL, err := url.Parse(storage.setting.PublicBaseURL)
		if err != nil {
			return "", err
		}
		publicURL.Path = path.Join(publicURL.Path, objectKey)
		publicURL.RawPath = ""
		return publicURL.String(), nil
	}
	return storage.client.PresignedGetURL(ctx, objectKey, time.Duration(storage.setting.URLExpireSeconds)*time.Second)
}

// ResolveStoredMediaURL refreshes access to a stored COS object. Ordinary URLs
// and historical inline sources are returned unchanged.
func ResolveStoredMediaURL(ctx context.Context, source string) (string, error) {
	key, stored := strings.CutPrefix(source, COSObjectKeyReferencePrefix)
	if !stored {
		return source, nil
	}
	if key == "" {
		return "", errors.New("empty COS object key")
	}
	storage, err := NewCOSStorage()
	if err != nil {
		return "", err
	}
	return storage.URL(ctx, key)
}

func (storage *COSStorage) Delete(ctx context.Context, objectKey string) error {
	if storage == nil || storage.client == nil {
		return ErrCOSStorageNotConfigured
	}
	return storage.client.Delete(ctx, objectKey)
}

// SyncLifecycle updates only the lifecycle rule owned by this application and
// preserves all rules configured elsewhere on the bucket.
func (storage *COSStorage) SyncLifecycle(ctx context.Context) error {
	if storage == nil || storage.client == nil {
		return ErrCOSStorageNotConfigured
	}
	if err := system_setting.ValidateCOSStorageRetentionDays(storage.setting.RetentionDays); err != nil {
		return err
	}
	lifecycleClient, ok := storage.client.(cosLifecycleClient)
	if !ok {
		return errors.New("COS 生命周期管理不可用")
	}

	lifecycle, err := lifecycleClient.GetLifecycle(ctx)
	if err != nil {
		return err
	}
	var existingRules []cos.BucketLifecycleRule
	if lifecycle != nil {
		existingRules = lifecycle.Rules
	}
	rules := make([]cos.BucketLifecycleRule, 0, len(existingRules)+1)
	for _, rule := range existingRules {
		if rule.ID != system_setting.COSStorageLifecycleRuleID {
			rules = append(rules, rule)
		}
	}
	rules = append(rules, cos.BucketLifecycleRule{
		ID:     system_setting.COSStorageLifecycleRuleID,
		Status: "Enabled",
		Filter: &cos.BucketLifecycleFilter{
			Prefix: system_setting.COSStoragePlatformPrefix + "/",
		},
		Expiration: &cos.BucketLifecycleExpiration{
			Days: storage.setting.RetentionDays,
		},
	})

	return lifecycleClient.PutLifecycle(ctx, &cos.BucketPutLifecycleOptions{Rules: rules})
}

// SyncCOSStorageLifecycle applies the platform retention rule using the
// currently saved COS credentials and settings.
func SyncCOSStorageLifecycle(ctx context.Context) error {
	storage, err := NewCOSStorage()
	if err != nil {
		return err
	}
	return storage.SyncLifecycle(ctx)
}

func (storage *COSStorage) objectKey(fileID, filename string) string {
	parts := []string{
		system_setting.COSStoragePlatformPrefix,
		time.Now().UTC().Format("2006/01"),
		fileID + safeExtension(filename),
	}
	return path.Join(parts...)
}

func safeExtension(filename string) string {
	extension := path.Ext(filename)
	if len(extension) > 16 {
		return ""
	}
	for _, character := range extension {
		if character != '.' && (character < '0' || character > '9') && (character < 'A' || character > 'Z') && (character < 'a' || character > 'z') {
			return ""
		}
	}
	return strings.ToLower(extension)
}

func (client *tencentCOSObjectClient) Put(ctx context.Context, objectKey string, content io.Reader, contentType string, bytes int64) error {
	_, err := client.client.Object.Put(ctx, objectKey, content, &cos.ObjectPutOptions{
		ObjectPutHeaderOptions: &cos.ObjectPutHeaderOptions{
			ContentType:   contentType,
			ContentLength: bytes,
		},
	})
	return err
}

func (client *tencentCOSObjectClient) Delete(ctx context.Context, objectKey string) error {
	_, err := client.client.Object.Delete(ctx, objectKey)
	return err
}

func (client *tencentCOSObjectClient) PresignedGetURL(ctx context.Context, objectKey string, expiry time.Duration) (string, error) {
	presignedURL, err := client.client.Object.GetPresignedURL2(ctx, http.MethodGet, objectKey, expiry, nil)
	if err != nil {
		return "", err
	}
	return presignedURL.String(), nil
}

func (client *tencentCOSObjectClient) GetLifecycle(ctx context.Context) (*cos.BucketGetLifecycleResult, error) {
	lifecycle, _, err := client.client.Bucket.GetLifecycle(ctx)
	if cos.IsNotFoundError(err) {
		return &cos.BucketGetLifecycleResult{}, nil
	}
	return lifecycle, err
}

func (client *tencentCOSObjectClient) PutLifecycle(ctx context.Context, options *cos.BucketPutLifecycleOptions) error {
	_, err := client.client.Bucket.PutLifecycle(ctx, options)
	return err
}
