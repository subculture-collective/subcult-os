package app

import (
	"strings"
	"testing"
)

func TestLoadedConfigNamesTheMissingProductionOrigin(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("PUBLIC_WEB_URL", "")
	if err := LoadConfig().Validate(); err == nil || !strings.Contains(err.Error(), "PUBLIC_WEB_URL is required in production") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadedConfigRequiresAKnownEnvironment(t *testing.T) {
	for value, valid := range map[string]bool{"": false, "prod": false, "staging": false, "development": true, " Test ": true} {
		t.Setenv("APP_ENV", value)
		t.Setenv("PUBLIC_WEB_URL", "")
		config := LoadConfig()
		err := config.Validate()
		if valid && (err != nil || config.PublicWebURL != "http://localhost:5173") {
			t.Errorf("APP_ENV=%q: origin = %q, err = %v", value, config.PublicWebURL, err)
		}
		if !valid && (err == nil || !strings.Contains(err.Error(), "APP_ENV")) {
			t.Errorf("APP_ENV=%q: err = %v", value, err)
		}
	}
}

func TestLoadedConfigTakesOnlyAPlainReportAddress(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	for value, valid := range map[string]bool{"": true, "report@example.test": true, "Reports <report@example.test>": false, "example.test": false} {
		t.Setenv("REPORT_EMAIL", value)
		if err := LoadConfig().Validate(); (err == nil) != valid {
			t.Errorf("REPORT_EMAIL=%q: err = %v", value, err)
		}
	}
}
