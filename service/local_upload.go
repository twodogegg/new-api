package service

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/QuantumNous/new-api/setting/system_setting"
)

const LocalUploadPrefix = "local/"

func LocalUploadPath(key string) (string, error) {
	token, ok := strings.CutPrefix(key, LocalUploadPrefix)
	if !ok || len(token) != 64 {
		return "", fmt.Errorf("invalid local upload key")
	}
	if _, err := hex.DecodeString(token); err != nil || token != strings.ToLower(token) {
		return "", fmt.Errorf("invalid local upload key")
	}
	dir := os.Getenv("LOCAL_UPLOAD_DIR")
	if dir == "" {
		dir = "./uploads"
	}
	return filepath.Join(dir, token), nil
}

func SaveLocalUpload(content io.Reader) (string, error) {
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "", err
	}
	key := LocalUploadPrefix + hex.EncodeToString(token[:])
	path, err := LocalUploadPath(key)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	_, copyErr := io.Copy(file, content)
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(path)
		if copyErr != nil {
			return "", copyErr
		}
		return "", closeErr
	}
	return key, nil
}

func LocalUploadURL(key string) (string, error) {
	if _, err := LocalUploadPath(key); err != nil {
		return "", err
	}
	base := strings.TrimRight(strings.TrimSpace(system_setting.ServerAddress), "/")
	parsed, err := url.Parse(base)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("invalid server address")
	}
	return base + "/media/uploads/" + strings.TrimPrefix(key, LocalUploadPrefix), nil
}
