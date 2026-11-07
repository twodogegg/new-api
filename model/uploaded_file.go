package model

import "github.com/QuantumNous/new-api/common"

// UploadedFile records a platform-managed media object. The object itself is
// stored in COS or local storage; this model owns the public file ID and user boundary.
type UploadedFile struct {
	ID          string `json:"id" gorm:"primaryKey;size:64"`
	UserId      int    `json:"user_id" gorm:"not null;index"`
	Filename    string `json:"filename" gorm:"not null;size:255"`
	Purpose     string `json:"purpose" gorm:"not null;size:64"`
	ObjectKey   string `json:"-" gorm:"not null;uniqueIndex;size:255"`
	ContentType string `json:"-" gorm:"not null;size:128"`
	Bytes       int64  `json:"bytes" gorm:"not null"`
	CreatedAt   int64  `json:"created_at" gorm:"autoCreateTime;index"`
}

func GenerateUploadedFileID() string {
	return "file_" + common.GetUUID()
}

func (file *UploadedFile) Insert() error {
	return DB.Create(file).Error
}

func GetUploadedFile(userID int, fileID string) (*UploadedFile, bool, error) {
	if fileID == "" {
		return nil, false, nil
	}
	file := &UploadedFile{}
	exists, err := RecordExist(DB.Where("user_id = ? AND id = ?", userID, fileID).First(file).Error)
	if err != nil || !exists {
		return nil, exists, err
	}
	return file, true, nil
}
