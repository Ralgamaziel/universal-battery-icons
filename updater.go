package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"sync/atomic"
	"time"

	"universal-battery-icons/internal/i18n"
	"universal-battery-icons/internal/notify"
	"universal-battery-icons/internal/tray"
	"universal-battery-icons/internal/update"
)

// version is set by build.ps1; other builds do not update themselves.
var version string

const updateInterval = 24 * time.Hour

// restart is set when the app must start again as it quits.
var restart atomic.Bool

// startAgain runs the executable again, possibly a new version of it.
func startAgain() {
	exe, err := os.Executable()
	if err == nil {
		err = exec.Command(exe).Start()
	}
	if err != nil {
		log.Printf("Could not start again: %v", err)
	}
}

// updates looks for a new version at startup, once a day and when asked, and
// installs it when the user clicks the menu entry.
func updates(quit func()) {
	exe, err := os.Executable()
	if err != nil {
		log.Printf("Updates: %v", err)
		return
	}
	go update.CleanUp(exe)

	ticker := time.NewTicker(updateInterval)
	defer ticker.Stop()
	var found *update.Release
	// check looks for a newer version. When the user asked, it always says
	// what it found; otherwise it only announces a version once.
	check := func(asked bool) {
		if version == "" {
			if asked {
				notify.Show(i18n.T("Mises à jour"), i18n.T("Cette version de développement ne se met pas à jour."))
			}
			return
		}
		r, err := update.Check(context.Background(), version)
		if err != nil {
			log.Printf("Update check: %v", err)
			if asked {
				notify.Show(i18n.T("Recherche impossible"), err.Error())
			}
			return
		}
		if r == nil {
			if asked {
				notify.Show(i18n.T("Aucune mise à jour"), fmt.Sprintf(i18n.T("La version %s est la plus récente."), version))
			}
			return
		}
		announced := found != nil && found.Version == r.Version
		found = r
		if announced && !asked {
			return
		}
		log.Printf("Version %s is available", r.Version)
		tray.SetUpdate(r.Version)
		notify.Show(i18n.T("Mise à jour disponible"), fmt.Sprintf(i18n.T("Version %s : clic droit sur l'icône pour l'installer."), r.Version))
	}
	check(false)
	for {
		select {
		case <-ticker.C:
			check(false)
		case <-tray.CheckRequested():
			check(true)
		case <-tray.UpdateRequested():
			if found == nil {
				continue
			}
			if err := update.Install(context.Background(), found, exe); err != nil {
				log.Printf("Update failed: %v", err)
				notify.Show(i18n.T("Mise à jour impossible"), err.Error())
				continue
			}
			restart.Store(true)
			quit()
			return
		}
	}
}
