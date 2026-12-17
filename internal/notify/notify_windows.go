//go:build windows

// Package notify shows Windows toast notifications through the Windows
// Runtime COM API (no PowerShell process).
package notify

import (
	"encoding/xml"
	"log"
	"os"
	"runtime"
	"strings"

	"git.sr.ht/~jackmordaunt/go-toast/v2/wintoast"
)

type message struct{ title, body string }

var queue = make(chan message, 8)

// Init registers the application with Windows (display name, icon and
// activation handler under HKCU\Software\Classes) and starts the
// notification worker. onClick runs when the user clicks a notification.
func Init(appID, iconPath string, onClick func()) {
	exe, _ := os.Executable()
	data := wintoast.AppData{AppID: appID, IconPath: iconPath, ActivationExe: exe}
	if err := wintoast.SetAppData(data); err != nil {
		log.Printf("Notifications: could not register app: %v", err)
	}
	wintoast.SetActivationCallback(func(_, args string, _ []wintoast.UserData) {
		log.Printf("Notification clicked (%q)", args)
		if onClick != nil {
			onClick()
		}
	})
	go worker(appID)
}

// Show queues a notification; it never blocks the caller.
func Show(title, body string) {
	select {
	case queue <- message{title, body}:
	default:
		log.Printf("Notifications: queue full, dropped %q", title)
	}
}

// worker keeps every COM call on one OS thread, which WinRT requires once
// it is initialised on that thread.
func worker(appID string) {
	runtime.LockOSThread()
	for m := range queue {
		if err := wintoast.Push(appID, toastXML(m.title, m.body)); err != nil {
			log.Printf("Notification failed: %v", err)
		}
	}
}

func toastXML(title, body string) string {
	var b strings.Builder
	b.WriteString(`<toast launch="widget"><visual><binding template="ToastGeneric"><text>`)
	xml.EscapeText(&b, []byte(title))
	b.WriteString(`</text><text>`)
	xml.EscapeText(&b, []byte(body))
	b.WriteString(`</text></binding></visual><audio src="ms-winsoundevent:Notification.Default"/></toast>`)
	return b.String()
}
