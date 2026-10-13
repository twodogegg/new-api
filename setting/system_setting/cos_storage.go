package system_setting

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/setting/config"
)

const (
	DefaultCOSStorageURLExpireSeconds = 24 * 60 * 60
	MaxCOSStorageRetentionDays        = 14
	DefaultCOSStorageRetentionDays    = MaxCOSStorageRetentionDays
	COSStorageUploadPrefix            = "new-api-uploads"
	COSStoragePlatformPrefix          = COSStorageUploadPrefix + "/platform"
	COSStorageLifecycleRuleID         = "new-api-platform-upload-retention"
)

// COSStorageSetting configures Tencent Cloud COS for platform-managed media.
// Credentials are intentionally excluded from the admin option read response.
type COSStorageSetting struct {
	Enabled          bool   `json:"enabled"`
	SecretID         string `json:"secret_id"`
	SecretKey        string `json:"secret_key"`
	Region           string `json:"region"`
	Bucket           string `json:"bucket"`
	Prefix           string `json:"prefix"`
	PublicBaseURL    string `json:"public_base_url"`
	URLExpireSeconds int    `json:"url_expire_seconds"`
	RetentionDays    int    `json:"retention_days"`
}

var cosStorageSetting = COSStorageSetting{
	Prefix:           COSStorageUploadPrefix,
	URLExpireSeconds: DefaultCOSStorageURLExpireSeconds,
	RetentionDays:    DefaultCOSStorageRetentionDays,
}

func init() {
	config.GlobalConfig.Register("cos_storage", &cosStorageSetting)
}

func GetCOSStorageSetting() COSStorageSetting {
	return cosStorageSetting
}

func ValidateCOSStorageRetentionDays(days int) error {
	if days < 1 || days > MaxCOSStorageRetentionDays {
		return fmt.Errorf("COS 文件保留天数必须在 1 到 %d 天之间", MaxCOSStorageRetentionDays)
	}
	return nil
}

func ValidateCOSStorageSetting(setting COSStorageSetting) error {
	if setting.PublicBaseURL != "" {
		parsed, err := url.Parse(setting.PublicBaseURL)
		if err != nil || parsed.Host == "" || parsed.User != nil || parsed.Scheme != "https" || parsed.RawQuery != "" || parsed.Fragment != "" || strings.ContainsAny(setting.PublicBaseURL, "?#") {
			return fmt.Errorf("COS 公开访问基础 URL 必须是有效的 HTTPS 地址")
		}
	}
	if !setting.Enabled {
		return nil
	}
	if err := ValidateCOSStorageRetentionDays(setting.RetentionDays); err != nil {
		return err
	}
	for _, field := range []struct {
		name  string
		value string
	}{
		{"SecretId", setting.SecretID},
		{"SecretKey", setting.SecretKey},
		{"地域", setting.Region},
		{"Bucket", setting.Bucket},
	} {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("启用腾讯云 COS 前必须填写%s", field.name)
		}
	}
	if setting.URLExpireSeconds <= 0 {
		return fmt.Errorf("COS 预签名 URL 有效期必须大于 0")
	}
	return nil
}
