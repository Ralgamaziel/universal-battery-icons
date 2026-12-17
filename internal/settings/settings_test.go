package settings

import (
	"os"
	"path/filepath"
	"testing"

	"universal-battery-icons/internal/config"
)

// isolate points the settings at an empty temporary folder.
func isolate(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("AppData", root) // os.UserConfigDir on Windows
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)
	mu.Lock()
	loaded = false
	mu.Unlock()
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	return Dir()
}

func TestDefaults(t *testing.T) {
	isolate(t)
	s := Get()
	if s.IconMode != IconGradient || s.AlertThreshold != config.DefaultAlertThreshold || s.WidgetVisible {
		t.Fatalf("unexpected defaults: %+v", s)
	}
}

func TestSaveAndReload(t *testing.T) {
	isolate(t)
	x, y := int32(-120), int32(300)
	Update(func(s *Settings) {
		s.AlertThreshold = 0
		s.ActiveDevice = "1038:22A1"
		s.WidgetX, s.WidgetY = &x, &y
	})

	mu.Lock()
	loaded = false
	mu.Unlock()
	s := Get()
	if s.AlertThreshold != 0 || s.ActiveDevice != "1038:22A1" || s.WidgetX == nil || *s.WidgetX != -120 || *s.WidgetY != 300 {
		t.Fatalf("settings not reloaded: %+v", s)
	}
}

func TestNormalize(t *testing.T) {
	isolate(t)
	Update(func(s *Settings) { s.IconMode = "pink"; s.AlertThreshold = 250 })
	s := Get()
	if s.IconMode != IconGradient || s.AlertThreshold != config.DefaultAlertThreshold {
		t.Fatalf("invalid values kept: %+v", s)
	}
}

func TestCorruptFile(t *testing.T) {
	dir := isolate(t)
	os.WriteFile(filepath.Join(dir, fileName), []byte("{not json"), 0o600)
	if s := Get(); s.AlertThreshold != config.DefaultAlertThreshold {
		t.Fatalf("corrupt file not replaced by defaults: %+v", s)
	}
}

func TestChargeAlertMigration(t *testing.T) {
	old := defaults()
	old.NoFullChargeAlert = true // turned off with version 1.10
	normalize(&old)
	if old.ChargeAlert != 0 || old.NoFullChargeAlert {
		t.Fatalf("got %+v", old)
	}
}
