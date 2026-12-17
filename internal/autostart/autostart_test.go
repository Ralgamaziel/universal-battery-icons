//go:build windows

package autostart

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMissing(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "my app.exe")
	if !missing(`"` + exe + `"`) {
		t.Fatal("an absent file was not reported missing")
	}
	if err := os.WriteFile(exe, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if missing(`"` + exe + `"`) {
		t.Fatal("an existing file was reported missing")
	}
}
