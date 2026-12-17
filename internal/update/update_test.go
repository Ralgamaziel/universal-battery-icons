package update

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// serve publishes a fake release holding exe, with the given checksum.
func serve(t *testing.T, tag, exe, digest string) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			fmt.Fprintf(w, `{"tag_name":%q,"assets":[
				{"name":"universal-battery-icons.exe","browser_download_url":"%[2]s/dl/exe"},
				{"name":"universal-battery-icons.exe.sha256","browser_download_url":"%[2]s/dl/sha"}]}`, tag, server.URL)
		case "/dl/exe":
			fmt.Fprint(w, exe)
		case "/dl/sha":
			fmt.Fprintf(w, "%s  universal-battery-icons.exe\n", digest)
		}
	}))
	oldLatest, oldPrefix := latestURL, downloadPrefix
	latestURL, downloadPrefix = server.URL+"/latest", server.URL+"/dl/"
	t.Cleanup(func() {
		server.Close()
		latestURL, downloadPrefix = oldLatest, oldPrefix
	})
}

func TestCheckVersions(t *testing.T) {
	serve(t, "v1.13.0", "", "")
	for current, want := range map[string]bool{
		"1.12.0": true, "1.9.9": true, "1.13.0": false, "1.14.0": false, "": false,
	} {
		r, err := Check(context.Background(), current)
		if err != nil || (r != nil) != want {
			t.Errorf("Check(%q) = %v, %v; want a release: %v", current, r, err, want)
		}
	}
}

func TestInstall(t *testing.T) {
	good := fmt.Sprintf("%x", sha256.Sum256([]byte("new")))
	for name, tt := range map[string]struct {
		digest, want string
	}{
		"good checksum": {good, "new"},
		"bad checksum":  {"00", "old"},
	} {
		t.Run(name, func(t *testing.T) {
			serve(t, "v2.0.0", "new", tt.digest)
			exe := filepath.Join(t.TempDir(), "universal-battery-icons.exe")
			if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
				t.Fatal(err)
			}
			r, err := Check(context.Background(), "1.0.0")
			if err != nil || r == nil {
				t.Fatal(r, err)
			}
			err = Install(context.Background(), r, exe)
			if (err == nil) != (tt.want == "new") {
				t.Fatalf("Install: %v", err)
			}
			if got, _ := os.ReadFile(exe); string(got) != tt.want {
				t.Fatalf("exe holds %q, want %q", got, tt.want)
			}
			CleanUp(exe)
			if files, _ := os.ReadDir(filepath.Dir(exe)); len(files) != 1 {
				t.Fatalf("leftover files: %v", files)
			}
		})
	}
}

// The former executable can be in use: the update must go through anyway.
func TestInstallWithOldExecutableInUse(t *testing.T) {
	serve(t, "v2.0.0", "new", fmt.Sprintf("%x", sha256.Sum256([]byte("new"))))
	exe := filepath.Join(t.TempDir(), "app.exe")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	// A folder that is not empty cannot be removed, like a running file.
	if err := os.MkdirAll(filepath.Join(oldPath(exe), "busy"), 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := Check(context.Background(), "1.0.0")
	if err != nil || r == nil {
		t.Fatal(r, err)
	}
	if err := Install(context.Background(), r, exe); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "new" {
		t.Fatalf("exe holds %q", got)
	}
	if n := len(replaced(exe)); n != 2 {
		t.Fatalf("%d executables set aside, want 2", n)
	}
}
