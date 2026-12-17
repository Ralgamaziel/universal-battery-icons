//go:build windows

// universal-battery-icons addition: more than one notification-area icon. Extra icons
// belong to the same hidden window as the main one, so clicking any of them
// opens the same menu.

package systray

import (
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

const nifIcon, nifTip = 0x00000002, 0x00000004

var onLeftClick atomic.Value // holds a func()

// SetOnLeftClick makes a left click on any of the icons call f instead of
// opening the menu, which stays on the right click.
func SetOnLeftClick(f func()) { onLeftClick.Store(f) }

// SetExtraIcon adds or updates an additional icon. n starts at 1 and
// identifies the icon; keep it stable so Windows remembers where the user
// placed it. Call it only once systray is ready.
func SetExtraIcon(n uint32, iconBytes []byte, tooltip string) {
	path, err := iconBytesToFilePath(iconBytes)
	if err != nil {
		log.Errorf("Unable to write icon data to temp file: %v", err)
		return
	}
	icon, err := wt.loadIconFrom(path)
	if err != nil {
		log.Errorf("Unable to load extra icon: %v", err)
		return
	}
	tip, err := windows.UTF16FromString(tooltip)
	if err != nil {
		log.Errorf("Invalid tooltip: %v", err)
		return
	}

	wt.muNID.Lock()
	defer wt.muNID.Unlock()
	if wt.nid == nil {
		return
	}
	nid, exists := wt.extra[n]
	if !exists {
		nid = &notifyIconData{
			Wnd:             wt.nid.Wnd,
			ID:              wt.nid.ID + n,
			CallbackMessage: wt.nid.CallbackMessage,
			Flags:           wt.nid.Flags & 0x00000001, // NIF_MESSAGE
		}
		nid.Size = uint32(unsafe.Sizeof(*nid))
		if wt.extra == nil {
			wt.extra = make(map[uint32]*notifyIconData)
		}
		wt.extra[n] = nid
	}
	nid.Icon = icon
	nid.Tip = [len(nid.Tip)]uint16{}
	copy(nid.Tip[:len(nid.Tip)-1], tip)
	nid.Flags |= nifIcon | nifTip

	// Modify first; add if the icon is not there yet (new, or a previous add
	// failed because the taskbar was not ready).
	if exists && nid.modify() == nil {
		return
	}
	if err := nid.add(); err != nil {
		log.Errorf("Unable to add extra icon: %v", err)
	}
}

// RemoveExtraIcon removes an icon added with SetExtraIcon.
func RemoveExtraIcon(n uint32) {
	wt.muNID.Lock()
	defer wt.muNID.Unlock()
	if nid, ok := wt.extra[n]; ok {
		nid.delete()
		delete(wt.extra, n)
	}
}
