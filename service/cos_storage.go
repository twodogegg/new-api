package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/setting/system_setting"
	cos "github.com/tencentyun/cos-go-sdk-v5"
)

var ErrCOSStorageNotConfigured = errors.New("腾讯云 COS 素材存储未配置或未启用")

type cosObjectClient interface {
	Put(context.Context, string, io.Reader, string, int64) error
	Delete(context.Context, string) error
	PresignedGetURL(context.Context, string, time.Duration) (string, error)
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

func (storage *COSStorage) Delete(ctx context.Context, objectKey string) error {
	if storage == nil || storage.client == nil {
		return ErrCOSStorageNotConfigured
	}
	return storage.client.Delete(ctx, objectKey)
}

func (storage *COSStorage) objectKey(fileID, filename string) string {
	prefix := strings.Trim(strings.TrimSpace(storage.setting.Prefix), "/")
	parts := []string{}
	for _, segment := range strings.Split(prefix, "/") {
		if segment != "" && segment != "." && segment != ".." {
			parts = append(parts, segment)
		}
	}
	parts = append(parts, "uploads", time.Now().UTC().Format("2006/01"), fileID+safeExtension(filename))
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
