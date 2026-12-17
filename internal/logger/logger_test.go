package logger

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestToggle(t *testing.T) {
	p := filepath.Join(t.TempDir(), fileName)
	start(p, false)
	defer Close()
	if Enabled() {
		t.Fatal("enabled without a log file")
	}
	if _, ok := Path(); ok {
		t.Fatal("found a log that does not exist")
	}

	if err := SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	log.Print("hello")
	if got, ok := Path(); !ok || got != p {
		t.Fatalf("Path() = %q %v", got, ok)
	}

	if err := SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("the log file is still there: logging would restart")
	}
	got, ok := Path()
	if !ok || got != p+".old" {
		t.Fatalf("Path() = %q %v", got, ok)
	}
	if data, _ := os.ReadFile(got); !strings.Contains(string(data), "hello") {
		t.Fatalf("messages lost: %q", data)
	}
}
