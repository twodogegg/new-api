package system_setting

import "testing"

func TestValidateCOSStorageSetting(t *testing.T) {
	valid := COSStorageSetting{
		Enabled:          true,
		SecretID:         "id",
		SecretKey:        "key",
		Region:           "ap-guangzhou",
		Bucket:           "example-1250000000",
		URLExpireSeconds: DefaultCOSStorageURLExpireSeconds,
		RetentionDays:    DefaultCOSStorageRetentionDays,
	}
	if err := ValidateCOSStorageSetting(valid); err != nil {
		t.Fatalf("expected valid setting, got %v", err)
	}
	valid.PublicBaseURL = "http://demo.example.com"
	if err := ValidateCOSStorageSetting(valid); err == nil {
		t.Fatal("expected non-HTTPS public base URL to be rejected")
	}
	valid.PublicBaseURL = "https://demo.example.com/media?version=1"
	if err := ValidateCOSStorageSetting(valid); err == nil {
		t.Fatal("expected public base URL query to be rejected")
	}
	valid.PublicBaseURL = "https://demo.example.com/media#fragment"
	if err := ValidateCOSStorageSetting(valid); err == nil {
		t.Fatal("expected public base URL fragment to be rejected")
	}
	valid.PublicBaseURL = "https://demo.example.com/media#"
	if err := ValidateCOSStorageSetting(valid); err == nil {
		t.Fatal("expected empty public base URL fragment to be rejected")
	}
	valid.PublicBaseURL = "https://user:password@demo.example.com/media"
	if err := ValidateCOSStorageSetting(valid); err == nil {
		t.Fatal("expected public base URL credentials to be rejected")
	}
	valid.PublicBaseURL = ""

	valid.SecretKey = ""
	if err := ValidateCOSStorageSetting(valid); err == nil {
		t.Fatal("expected missing credential to be rejected")
	}

	valid.Enabled = false
	if err := ValidateCOSStorageSetting(valid); err != nil {
		t.Fatalf("disabled setting should not require credentials, got %v", err)
	}

	valid.Enabled = true
	valid.SecretKey = "key"
	valid.RetentionDays = 0
	if err := ValidateCOSStorageSetting(valid); err == nil {
		t.Fatal("expected zero retention days to be rejected")
	}
	valid.RetentionDays = MaxCOSStorageRetentionDays + 1
	if err := ValidateCOSStorageSetting(valid); err == nil {
		t.Fatal("expected retention beyond the COS safety limit to be rejected")
	}
}
