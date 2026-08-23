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
)

type fakeCOSObjectClient struct {
	objectKey   string
	contentType string
	bytes       int64
	expiry      time.Duration
	deletedKey  string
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

func TestCOSStorageUploadBuildsPlatformObjectKey(t *testing.T) {
	client := &fakeCOSObjectClient{}
	storage := &COSStorage{
		setting: system_setting.COSStorageSetting{Prefix: "media/../input"},
		client:  client,
	}
	_, err := storage.Upload(context.Background(), "file_test", "Person.PNG", "image/png", bytes.NewReader([]byte("image")), 5)
	require.NoError(t, err)
	assert.Regexp(t, `^media/input/uploads/\d{4}/\d{2}/file_test\.png$`, client.objectKey)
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
