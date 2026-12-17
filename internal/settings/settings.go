// Package settings stores the user's preferences in a single JSON file under
// %APPDATA%\Universal Battery Icons. All accessors are safe for concurrent use.
package settings

import (
	"encoding/json"
	"log"
	"maps"
	"os"
	"path/filepath"
	"sync"

	"universal-battery-icons/internal/config"
)

const (
	IconGradient = "gradient"
	IconWhite    = "white"

	// Theme of the taskbar the icon is drawn for.
	ThemeAuto  = "auto" // follow the Windows setting
	ThemeLight = "light"
	ThemeDark  = "dark"

	// Looks of the tray icon.
	StyleDigits = "digits" // large level, nothing else
	StyleMarker = "marker" // level under a device mark
	StyleDark   = "dark"   // colored level on black, under a device mark
	StyleGauge  = "gauge"  // device picture above a level bar

	fileName = "settings.json"
)

// Settings holds every persisted preference.
type Settings struct {
	IconMode       string `json:"iconMode"`
	IconStyle      string `json:"iconStyle"`
	IconTheme      string `json:"iconTheme"`
	AlertThreshold int    `json:"alertThreshold"` // 0 disables low-battery alerts
	// DeviceThresholds overrides AlertThreshold per device ID. The map is
	// shared by the copies Get returns: replace it, never modify it.
	DeviceThresholds map[string]int `json:"deviceThresholds,omitempty"`
	// NoLowReminder turns off the daily reminder for a device that stays low.
	NoLowReminder bool `json:"noLowReminder,omitempty"`
	// ChargeAlert is the level a charging device must reach to be notified,
	// in percent; 0 disables it.
	ChargeAlert int `json:"chargeAlert"`
	// NoFullChargeAlert is what versions up to 1.10 saved instead.
	NoFullChargeAlert bool `json:"noFullChargeAlert,omitempty"`
	// Language of the interface: "fr", "en", or "" to follow Windows.
	Language string `json:"language,omitempty"`
	// PerDeviceIcons shows one tray icon per device instead of a single one.
	PerDeviceIcons bool `json:"perDeviceIcons,omitempty"`
	// HideOffDevices removes a device from the tray icons once it has been
	// off for a while.
	HideOffDevices bool   `json:"hideOffDevices,omitempty"`
	ActiveDevice   string `json:"activeDevice,omitempty"`
	WidgetVisible  bool   `json:"widgetVisible"`
	WidgetX        *int32 `json:"widgetX,omitempty"`
	WidgetY        *int32 `json:"widgetY,omitempty"`
}

var (
	mu      sync.Mutex
	current Settings
	loaded  bool
)

func defaults() Settings {
	return Settings{IconMode: IconGradient, IconStyle: StyleDark, IconTheme: ThemeAuto, AlertThreshold: config.DefaultAlertThreshold, ChargeAlert: 100}
}

// Dir returns the per-user configuration folder.
func Dir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return "."
	}
	return filepath.Join(base, config.AppName)
}

// Get returns a copy of the current settings, loading them on first use.
func Get() Settings {
	mu.Lock()
	defer mu.Unlock()
	loadLocked()
	return current
}

// SetDeviceThreshold sets a device's own low-battery level (0 disables its
// alerts). A negative value goes back to the general setting.
func (s *Settings) SetDeviceThreshold(id string, value int) {
	m := maps.Clone(s.DeviceThresholds)
	if m == nil {
		m = make(map[string]int)
	}
	if value < 0 {
		delete(m, id)
	} else {
		m[id] = value
	}
	s.DeviceThresholds = m
}

// Update applies change to the settings and saves them to disk.
func Update(change func(*Settings)) {
	mu.Lock()
	defer mu.Unlock()
	loadLocked()
	change(&current)
	normalize(&current)
	if err := saveLocked(); err != nil {
		log.Printf("Could not save settings: %v", err)
	}
}

func normalize(s *Settings) {
	if s.IconMode != IconWhite {
		s.IconMode = IconGradient
	}
	switch s.IconStyle {
	case StyleDigits, StyleMarker, StyleDark, StyleGauge:
	default:
		s.IconStyle = StyleDark
	}
	if s.IconTheme != ThemeLight && s.IconTheme != ThemeDark {
		s.IconTheme = ThemeAuto
	}
	if s.AlertThreshold < 0 || s.AlertThreshold > 100 {
		s.AlertThreshold = config.DefaultAlertThreshold
	}
	if s.ChargeAlert < 0 || s.ChargeAlert > 100 {
		s.ChargeAlert = 100
	}
	if s.NoFullChargeAlert {
		s.ChargeAlert, s.NoFullChargeAlert = 0, false
	}
	for id, value := range s.DeviceThresholds {
		if value < 0 || value > 100 {
			s.SetDeviceThreshold(id, -1)
		}
	}
}

func loadLocked() {
	if loaded {
		return
	}
	loaded = true
	current = defaults()

	data, err := os.ReadFile(filepath.Join(Dir(), fileName))
	if err != nil {
		return // first start
	}
	if err := json.Unmarshal(data, &current); err != nil {
		log.Printf("Settings file is invalid, using defaults: %v", err)
		current = defaults()
	}
	normalize(&current)
}

func saveLocked() error {
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(current, "", "  ")
	if err != nil {
		return err
	}
	// Write to a temporary file first so a crash never leaves a truncated file.
	path := filepath.Join(Dir(), fileName)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
