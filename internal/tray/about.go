package tray

import (
	"log"
	"os"
	"path/filepath"

	"github.com/getlantern/systray"

	"universal-battery-icons/internal/config"
	"universal-battery-icons/internal/i18n"
	"universal-battery-icons/internal/notify"
	"universal-battery-icons/internal/settings"
)

const releasesPage = "https://github.com/Ralgamaziel/universal-battery-icons/releases"

// version and licenses are what the About menu shows, see SetAbout.
var version, licenses string

// SetAbout gives the About menu the version of the app ("" for a development
// build) and the licenses it ships with. Call it before Build.
func SetAbout(appVersion, licenseText string) { version, licenses = appVersion, licenseText }

// aboutTitle names the app and its version.
func aboutTitle() string {
	if version == "" {
		return config.AppName + i18n.T(" (version de développement)")
	}
	return config.AppName + " " + version
}

func buildAboutMenu() {
	menu := systray.AddMenuItem(i18n.T("À propos"), "")
	menu.AddSubMenuItem(aboutTitle(), "").Disable()

	releases := menu.AddSubMenuItem(i18n.T("Téléchargement et notes de version"), releasesPage)
	onClick(releases, func() { report(openURL(releasesPage)) })
	folder := menu.AddSubMenuItem(i18n.T("Ouvrir le dossier des réglages"), "")
	onClick(folder, func() { report(openFolder(settings.Dir())) })
	licenseItem := menu.AddSubMenuItem(i18n.T("Licences"), "")
	onClick(licenseItem, func() { report(openLicenses()) })
}

// openLicenses writes the licenses next to the settings and shows them.
func openLicenses() error {
	if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
		return err
	}
	path := filepath.Join(settings.Dir(), "licenses.txt")
	if err := os.WriteFile(path, []byte(licenses), 0o600); err != nil {
		return err
	}
	return openText(path)
}

// report tells the user when something could not be opened.
func report(err error) {
	if err != nil {
		log.Printf("Could not open: %v", err)
		notify.Show(i18n.T("Ouverture impossible"), err.Error())
	}
}
