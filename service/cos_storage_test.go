package service

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	cos "github.com/tencentyun/cos-go-sdk-v5"
)

type fakeCOSObjectClient struct {
	objectKey    string
	contentType  string
	bytes        int64
	expiry       time.Duration
	deletedKey   string
	lifecycle    *cos.BucketGetLifecycleResult
	putLifecycle *cos.BucketPutLifecycleOptions
}

func (client *fakeCOSObjectClient) Delete(_ context.Context, objectKey string) error {
	client.deletedKey = objectKey
	return nil
}

func (client *fakeCOSObjectClient) Put(_ context.Context, objectKey string, _ io.Reader, contentType string, size int64) error {
	client.objectKey = objectKey
	client.contentType = contentType
	client.bytes = size
	return nil
}

func (client *fakeCOSObjectClient) PresignedGetURL(_ context.Context, _ string, expiry time.Duration) (string, error) {
	client.expiry = expiry
	return "https://cos.example.com/signed", nil
}

func (client *fakeCOSObjectClient) GetLifecycle(_ context.Context) (*cos.BucketGetLifecycleResult, error) {
	if client.lifecycle == nil {
		return &cos.BucketGetLifecycleResult{}, nil
	}
	return client.lifecycle, nil
}

func (client *fakeCOSObjectClient) PutLifecycle(_ context.Context, options *cos.BucketPutLifecycleOptions) error {
	client.putLifecycle = options
	return nil
}

func TestCOSStorageUploadBuildsPlatformObjectKey(t *testing.T) {
	client := &fakeCOSObjectClient{}
	storage := &COSStorage{
		setting: system_setting.COSStorageSetting{Prefix: "ignored"},
		client:  client,
	}
	_, err := storage.Upload(context.Background(), "file_test", "Person.PNG", "image/png", bytes.NewReader([]byte("image")), 5)
	require.NoError(t, err)
	assert.Regexp(t, `^new-api-uploads/platform/\d{4}/\d{2}/file_test\.png$`, client.objectKey)
	assert.Equal(t, "image/png", client.contentType)
	assert.EqualValues(t, 5, client.bytes)
}

func TestCOSStorageURLUsesPublicBaseURLOrPresignedURL(t *testing.T) {
	t.Run("public base URL", func(t *testing.T) {
		storage := &COSStorage{
			setting: system_setting.COSStorageSetting{PublicBaseURL: "https://media.example.com/base path/"},
			client:  &fakeCOSObjectClient{},
		}
		fileURL, err := storage.URL(context.Background(), "media/uploads/file.png")
		require.NoError(t, err)
		assert.Equal(t, "https://media.example.com/base%20path/media/uploads/file.png", fileURL)
	})

	t.Run("presigned URL", func(t *testing.T) {
		client := &fakeCOSObjectClient{}
		storage := &COSStorage{
			setting: system_setting.COSStorageSetting{URLExpireSeconds: 300},
			client:  client,
		}
		fileURL, err := storage.URL(context.Background(), "media/uploads/file.png")
		require.NoError(t, err)
		assert.Equal(t, "https://cos.example.com/signed", fileURL)
		assert.Equal(t, 5*time.Minute, client.expiry)
	})
}

func TestCOSStorageDelete(t *testing.T) {
	client := &fakeCOSObjectClient{}
	storage := &COSStorage{client: client}
	require.NoError(t, storage.Delete(context.Background(), "media/uploads/file.png"))
	assert.Equal(t, "media/uploads/file.png", client.deletedKey)
}

func TestCOSStorageSyncLifecyclePreservesOtherRules(t *testing.T) {
	client := &fakeCOSObjectClient{
		lifecycle: &cos.BucketGetLifecycleResult{
			Rules: []cos.BucketLifecycleRule{
				{ID: "owner-14-day-rule", Status: "Enabled", Filter: &cos.BucketLifecycleFilter{Prefix: "new-api-uploads/"}},
				{ID: system_setting.COSStorageLifecycleRuleID, Status: "Enabled", Expiration: &cos.BucketLifecycleExpiration{Days: 14}},
			},
		},
	}
	storage := &COSStorage{
		setting: system_setting.COSStorageSetting{RetentionDays: 3},
		client:  client,
	}

	require.NoError(t, storage.SyncLifecycle(context.Background()))
	require.NotNil(t, client.putLifecycle)
	require.Len(t, client.putLifecycle.Rules, 2)
	assert.Equal(t, "owner-14-day-rule", client.putLifecycle.Rules[0].ID)
	platformRule := client.putLifecycle.Rules[1]
	assert.Equal(t, system_setting.COSStorageLifecycleRuleID, platformRule.ID)
	assert.Equal(t, "Enabled", platformRule.Status)
	require.NotNil(t, platformRule.Filter)
	assert.Equal(t, system_setting.COSStoragePlatformPrefix+"/", platformRule.Filter.Prefix)
	require.NotNil(t, platformRule.Expiration)
	assert.Equal(t, 3, platformRule.Expiration.Days)
}
