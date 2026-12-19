package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnvSetsValuesWithoutOverridingEnvironment(t *testing.T) {
	const envKey = "DICE_BOT_CONFIG_TEST_VALUE"
	t.Setenv(envKey, "from-environment")
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte(envKey+"=from-file\nDICE_BOT_CONFIG_QUOTED=\"quoted value\"\n"), 0600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	if err := loadDotEnv(path); err != nil {
		t.Fatalf("loadDotEnv() error = %v", err)
	}
	if got := os.Getenv(envKey); got != "from-environment" {
		t.Errorf("environment value = %q, want existing value", got)
	}
	if got := os.Getenv("DICE_BOT_CONFIG_QUOTED"); got != "quoted value" {
		t.Errorf("quoted value = %q, want %q", got, "quoted value")
	}
	t.Cleanup(func() { _ = os.Unsetenv("DICE_BOT_CONFIG_QUOTED") })
}
