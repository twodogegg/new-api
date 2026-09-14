package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetUploadedFileScopesByUser(t *testing.T) {
	truncateTables(t)
	file := &UploadedFile{
		ID:          GenerateUploadedFileID(),
		UserId:      1,
		Filename:    "reference.png",
		Purpose:     "vision",
		ObjectKey:   "media/uploads/reference.png",
		ContentType: "image/png",
		Bytes:       128,
	}
	require.NoError(t, file.Insert())

	got, exists, err := GetUploadedFile(1, file.ID)
	require.NoError(t, err)
	require.True(t, exists)
	assert.Equal(t, file.ID, got.ID)

	got, exists, err = GetUploadedFile(2, file.ID)
	require.NoError(t, err)
	assert.False(t, exists)
	assert.Nil(t, got)
}
