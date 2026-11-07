package controller

import (
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/gin-gonic/gin"
)

const maxUploadedFileBytes int64 = 100 << 20

type uploadedFileResponse struct {
	ID        string `json:"id"`
	Object    string `json:"object"`
	Filename  string `json:"filename"`
	Purpose   string `json:"purpose,omitempty"`
	Bytes     int64  `json:"bytes"`
	CreatedAt int64  `json:"created_at"`
	URL       string `json:"url,omitempty"`
}

func CreateFile(c *gin.Context) {
	createUploadedFile(c, true)
}

func CreateNoTokenFile(c *gin.Context) {
	createUploadedFile(c, false)
}

func createUploadedFile(c *gin.Context, includePurpose bool) {
	var storage *service.COSStorage
	if system_setting.GetCOSStorageSetting().Enabled {
		var err error
		storage, err = service.NewCOSStorage()
		if err != nil {
			fileAPIError(c, http.StatusServiceUnavailable, "server_error", err.Error(), "")
			return
		}
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadedFileBytes+(1<<20))
	fileHeader, err := c.FormFile("file")
	if err != nil {
		if isRequestBodyTooLarge(err) {
			fileAPIError(c, http.StatusRequestEntityTooLarge, "invalid_request_error", "文件不能超过 100 MiB", "file")
			return
		}
		fileAPIError(c, http.StatusBadRequest, "invalid_request_error", "必须通过 file 字段上传文件", "file")
		return
	}
	if c.Request.MultipartForm != nil {
		defer c.Request.MultipartForm.RemoveAll()
	}
	if fileHeader.Size <= 0 {
		fileAPIError(c, http.StatusBadRequest, "invalid_request_error", "文件不能为空", "file")
		return
	}
	if fileHeader.Size > maxUploadedFileBytes {
		fileAPIError(c, http.StatusRequestEntityTooLarge, "invalid_request_error", "文件不能超过 100 MiB", "file")
		return
	}

	content, err := fileHeader.Open()
	if err != nil {
		fileAPIError(c, http.StatusBadRequest, "invalid_request_error", "无法读取上传文件", "file")
		return
	}
	defer content.Close()
	contentType, err := uploadedMediaContentType(content)
	if err != nil {
		fileAPIError(c, http.StatusBadRequest, "invalid_request_error", err.Error(), "file")
		return
	}

	filename := normalizedFilename(fileHeader)
	purpose, err := normalizedPurpose(includePurpose, c.PostForm("purpose"))
	if err != nil {
		fileAPIError(c, http.StatusBadRequest, "invalid_request_error", err.Error(), "purpose")
		return
	}
	file := &model.UploadedFile{
		ID:          model.GenerateUploadedFileID(),
		UserId:      c.GetInt("id"),
		Filename:    filename,
		Purpose:     purpose,
		ContentType: contentType,
		Bytes:       fileHeader.Size,
	}
	var objectKey string
	if storage != nil {
		objectKey, err = storage.Upload(c.Request.Context(), file.ID, file.Filename, file.ContentType, content, file.Bytes)
	} else {
		objectKey, err = service.SaveLocalUpload(content)
	}
	if err != nil {
		fileAPIError(c, http.StatusBadGateway, "server_error", "保存上传文件失败", "")
		return
	}
	file.ObjectKey = objectKey
	if err := file.Insert(); err != nil {
		var deleteErr error
		if storage != nil {
			deleteErr = storage.Delete(c.Request.Context(), objectKey)
		} else if path, pathErr := service.LocalUploadPath(objectKey); pathErr == nil {
			deleteErr = os.Remove(path)
		} else {
			deleteErr = pathErr
		}
		if deleteErr != nil {
			common.SysLog(fmt.Sprintf("failed to delete orphaned upload after database insert failure (file_id=%s)", file.ID))
		}
		fileAPIError(c, http.StatusInternalServerError, "server_error", "保存文件记录失败", "")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, fileResponse(file, "", includePurpose))
}

func GetFile(c *gin.Context) {
	getUploadedFile(c, true)
}

func GetNoTokenFile(c *gin.Context) {
	getUploadedFile(c, false)
}

func getUploadedFile(c *gin.Context, includePurpose bool) {
	file, found, err := model.GetUploadedFile(c.GetInt("id"), c.Param("file_id"))
	if err != nil {
		fileAPIError(c, http.StatusInternalServerError, "server_error", "查询文件失败", "")
		return
	}
	if !found {
		fileAPIError(c, http.StatusNotFound, "invalid_request_error", "文件不存在", "file_id")
		return
	}
	fileURL, err := uploadedFileURL(c, file.ObjectKey)
	if err != nil {
		if errors.Is(err, service.ErrCOSStorageNotConfigured) {
			fileAPIError(c, http.StatusServiceUnavailable, "server_error", err.Error(), "")
			return
		}
		fileAPIError(c, http.StatusBadGateway, "server_error", "生成文件访问地址失败", "")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, fileResponse(file, fileURL, includePurpose))
}

func DownloadFile(c *gin.Context) {
	file, found, err := model.GetUploadedFile(c.GetInt("id"), c.Param("file_id"))
	if err != nil {
		fileAPIError(c, http.StatusInternalServerError, "server_error", "查询文件失败", "")
		return
	}
	if !found {
		fileAPIError(c, http.StatusNotFound, "invalid_request_error", "文件不存在", "file_id")
		return
	}
	fileURL, err := uploadedFileURL(c, file.ObjectKey)
	if err != nil {
		if errors.Is(err, service.ErrCOSStorageNotConfigured) {
			fileAPIError(c, http.StatusServiceUnavailable, "server_error", err.Error(), "")
			return
		}
		fileAPIError(c, http.StatusBadGateway, "server_error", "生成文件访问地址失败", "")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Redirect(http.StatusTemporaryRedirect, fileURL)
}

func uploadedFileURL(c *gin.Context, key string) (string, error) {
	if strings.HasPrefix(key, service.LocalUploadPrefix) {
		return service.LocalUploadURL(key)
	}
	storage, err := service.NewCOSStorage()
	if err != nil {
		return "", err
	}
	return storage.URL(c.Request.Context(), key)
}

func ServeLocalUpload(c *gin.Context) {
	path, err := service.LocalUploadPath(service.LocalUploadPrefix + c.Param("token"))
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	http.ServeContent(c.Writer, c.Request, "", info.ModTime(), file)
}

func uploadedMediaContentType(content multipart.File) (string, error) {
	buffer := make([]byte, 512)
	read, err := content.Read(buffer)
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("无法识别文件类型")
	}
	if read == 0 {
		return "", fmt.Errorf("文件不能为空")
	}
	if _, err := content.Seek(0, io.SeekStart); err != nil {
		return "", fmt.Errorf("无法读取上传文件")
	}
	contentType := http.DetectContentType(buffer[:read])
	if !strings.HasPrefix(contentType, "image/") && !strings.HasPrefix(contentType, "video/") && !strings.HasPrefix(contentType, "audio/") && contentType != "application/ogg" {
		return "", fmt.Errorf("仅支持图片、视频或音频文件")
	}
	return contentType, nil
}

func normalizedPurpose(includePurpose bool, value string) (string, error) {
	if !includePurpose || strings.TrimSpace(value) == "" {
		return "vision", nil
	}
	purpose := strings.TrimSpace(value)
	if !utf8.ValidString(purpose) || utf8.RuneCountInString(purpose) > 64 {
		return "", fmt.Errorf("purpose 不能超过 64 个字符")
	}
	return purpose, nil
}

func normalizedFilename(fileHeader *multipart.FileHeader) string {
	filename := strings.TrimSpace(filepath.Base(fileHeader.Filename))
	if filename == "." || filename == "" {
		return "upload"
	}
	filename = strings.ToValidUTF8(filename, "")
	if utf8.RuneCountInString(filename) <= 255 {
		return filename
	}
	return string([]rune(filename)[:255])
}

func fileResponse(file *model.UploadedFile, fileURL string, includePurpose bool) uploadedFileResponse {
	response := uploadedFileResponse{
		ID:        file.ID,
		Object:    "file",
		Filename:  file.Filename,
		Bytes:     file.Bytes,
		CreatedAt: file.CreatedAt,
		URL:       fileURL,
	}
	if includePurpose {
		response.Purpose = file.Purpose
	}
	return response
}

func fileAPIError(c *gin.Context, status int, errorType, message, param string) {
	c.JSON(status, gin.H{
		"error": gin.H{
			"message": message,
			"type":    errorType,
			"param":   param,
		},
	})
}

func isRequestBodyTooLarge(err error) bool {
	var maxBytesError *http.MaxBytesError
	return errors.As(err, &maxBytesError)
}
