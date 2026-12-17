// Package logger enables the debug log only when the user asks for it.
package logger

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
)

const (
	fileName = "universal-battery-icons.log"
	maxSize  = 1 << 20 // rotate the log above 1 MiB
)

var (
	mu   sync.Mutex
	path string
	file *os.File // nil while logging is off
)

// Setup writes logs to universal-battery-icons.log next to the executable when that file
// already exists (or when UNIVERSAL_BATTERY_ICONS_DEBUG is set); otherwise logging is off.
func Setup() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.SetOutput(io.Discard)

	exe, err := os.Executable()
	if err != nil {
		exe = os.Args[0]
	}
	start(filepath.Join(filepath.Dir(exe), fileName), os.Getenv("UNIVERSAL_BATTERY_ICONS_DEBUG") != "")
}

func start(logPath string, force bool) {
	mu.Lock()
	path = logPath
	mu.Unlock()

	info, err := os.Stat(logPath)
	if err != nil && !force {
		return
	}
	if err == nil && info.Size() > maxSize {
		rotate(logPath)
	}
	if err := SetEnabled(true); err != nil {
		return
	}
	log.Printf("---- started, logging to %s", logPath)
}

// Enabled reports whether messages are being written to the log file.
func Enabled() bool {
	mu.Lock()
	defer mu.Unlock()
	return file != nil
}

// SetEnabled turns logging on or off, now and for the next starts: the log
// file's presence is what enables it. Turning it off keeps the messages in
// universal-battery-icons.log.old.
func SetEnabled(enable bool) error {
	mu.Lock()
	defer mu.Unlock()
	if enable == (file != nil) {
		return nil
	}
	if enable {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return err
		}
		file = f
		log.SetOutput(f)
		return nil
	}
	closeLocked()
	return rotate(path)
}

// Path returns the file to show the user: the current log, or the one kept
// when logging was turned off. ok is false when there is neither.
func Path() (string, bool) {
	mu.Lock()
	defer mu.Unlock()
	for _, p := range []string{path, path + ".old"} {
		if _, err := os.Stat(p); err == nil {
			return p, true
		}
	}
	return "", false
}

// Close closes the log file.
func Close() {
	mu.Lock()
	defer mu.Unlock()
	closeLocked()
}

func closeLocked() {
	if file == nil {
		return
	}
	log.SetOutput(io.Discard)
	file.Close()
	file = nil
}

func rotate(logPath string) error {
	os.Remove(logPath + ".old")
	return os.Rename(logPath, logPath+".old")
}
