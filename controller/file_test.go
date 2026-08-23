package controller

import (
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUploadedMediaContentTypeAcceptsImagesAndRejectsText(t *testing.T) {
	tests := []struct {
		name        string
		content     []byte
		contentType string
		wantErr     bool
	}{
		{
			name:        "png",
			content:     []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a},
			contentType: "image/png",
		},
		{
			name:    "text",
			content: []byte("not a media file"),
			wantErr: true,
		},
		{
			name:        "ogg",
			content:     []byte("OggS\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00"),
			contentType: "application/ogg",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			filePath := filepath.Join(t.TempDir(), "upload")
			require.NoError(t, os.WriteFile(filePath, test.content, 0o600))
			file, err := os.Open(filePath)
			require.NoError(t, err)
			defer file.Close()

			contentType, err := uploadedMediaContentType(file)
			if test.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.contentType, contentType)

			content, err := io.ReadAll(file)
			require.NoError(t, err)
			assert.Equal(t, test.content, content, "类型识别后必须将文件指针复位，才能完整上传")
		})
	}
}

func TestNormalizedPurpose(t *testing.T) {
	purpose, err := normalizedPurpose(true, "  video_reference ")
	require.NoError(t, err)
	assert.Equal(t, "video_reference", purpose)

	purpose, err = normalizedPurpose(false, "ignored")
	require.NoError(t, err)
	assert.Equal(t, "vision", purpose)

	_, err = normalizedPurpose(true, strings.Repeat("x", 65))
	assert.Error(t, err)
}

func TestNormalizedFilenameLimitsLength(t *testing.T) {
	filename := normalizedFilename(&multipart.FileHeader{Filename: strings.Repeat("a", 256) + ".png"})
	assert.Len(t, []rune(filename), 255)
}
