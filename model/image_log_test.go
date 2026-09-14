package model

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestGetImageLogImage(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&ImageLog{}))
	previous := DB
	DB = db
	t.Cleanup(func() { DB = previous })

	record := &ImageLog{
		UserId:              7,
		Username:            "alice",
		ModelName:           "gpt-image-1",
		Operation:           "generation",
		Images:              `["data:image/png;base64,AAAA","https://cdn.example.com/a.png"]`,
		ReferenceImages:     `["https://cdn.example.com/ref.jpg"]`,
		ImageCount:          2,
		ReferenceImageCount: 1,
		Status:              "success",
	}
	require.NoError(t, DB.Create(record).Error)

	source, exists, err := GetImageLogImage(nil, record.ID, "output", 0)
	require.NoError(t, err)
	require.True(t, exists)
	assert.Equal(t, "data:image/png;base64,AAAA", source)

	source, exists, err = GetImageLogImage(nil, record.ID, "output", 1)
	require.NoError(t, err)
	require.True(t, exists)
	assert.Equal(t, "https://cdn.example.com/a.png", source)

	source, exists, err = GetImageLogImage(nil, record.ID, "reference", 0)
	require.NoError(t, err)
	require.True(t, exists)
	assert.Equal(t, "https://cdn.example.com/ref.jpg", source)

	_, exists, err = GetImageLogImage(nil, record.ID, "output", 2)
	require.NoError(t, err)
	assert.False(t, exists)

	_, exists, err = GetImageLogImage(nil, record.ID, "reference", 5)
	require.NoError(t, err)
	assert.False(t, exists)

	owner := 7
	_, exists, err = GetImageLogImage(&owner, record.ID, "output", 0)
	require.NoError(t, err)
	assert.True(t, exists)

	other := 8
	_, exists, err = GetImageLogImage(&other, record.ID, "output", 0)
	require.NoError(t, err)
	assert.False(t, exists)

	broken := &ImageLog{UserId: 7, ModelName: "gpt-image-1", Images: "", ReferenceImages: "not-json"}
	require.NoError(t, DB.Create(broken).Error)
	_, exists, err = GetImageLogImage(nil, broken.ID, "output", 0)
	require.NoError(t, err)
	assert.False(t, exists)
	_, exists, err = GetImageLogImage(nil, broken.ID, "reference", 0)
	require.NoError(t, err)
	assert.False(t, exists)
}
