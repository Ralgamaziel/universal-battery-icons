//go:build windows

// Package widget shows a small always-on-top window with every device's battery.
// The window lives on its own locked OS thread with its own message loop.
package widget

import (
	"log"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"universal-battery-icons/internal/battery"
	"universal-battery-icons/internal/history"
	"universal-battery-icons/internal/i18n"
	"universal-battery-icons/internal/settings"
)

const (
	wmDestroy       = 0x0002
	wmPaint         = 0x000F
	wmClose         = 0x0010
	wmEraseBkgnd    = 0x0014
	wmExitSizeMove  = 0x0232
	wmDeviceChange  = 0x0219
	dbtDevArrival   = 0x8000
	dbtDevRemoved   = 0x8004
	dbtNodesChanged = 0x0007
	dbtTypInterface = 5
	wmDpiChanged    = 0x02E0
	wmPowerBcast    = 0x0218
	wmSettingChange = 0x001A
	pbtResumeAuto   = 0x0012
	pbtResumeSusp   = 0x0007
	wmAppRefresh    = 0x8001
	wmAppShow       = 0x8002
	wmAppHide       = 0x8003
	wmAppShutdown   = 0x8004
	wmAppToggle     = 0x8005
	wsCaption       = 0x00C00000
	wsSysMenu       = 0x00080000
	wsPopup         = 0x80000000
	wsExToolWindow  = 0x00000080
	wsExTopmost     = 0x00000008
	wsExNoActivate  = 0x08000000
	swHide          = 0
	swShowNoActive  = 4
	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	dtLeft          = 0x0000
	dtRight         = 0x0002
	dtVCenter       = 0x0004
	dtSingleLine    = 0x0020
	dtEndEllipsis   = 0x8000
	bkTransparent   = 1
	srcCopy         = 0x00CC0020
	spiGetWorkArea  = 0x0030
	monitorNull     = 0
	monitorNearest  = 2
	idcArrow        = 32512
	fwNormal        = 400
	fwSemiBold      = 600
	cleartypeQual   = 5
	defaultCharset  = 1
	hwndTopmost     = ^uintptr(0) // HWND_TOPMOST = -1
	baseDPI         = 96
	clientWidth     = 270
	padding         = 14
	rowHeight       = 46
	textHeight      = 20
	barOffset       = 25
	barHeight       = 6
	levelTextWidth  = 120
	detailHeight    = 18
	curveGap        = 6
	curveHeight     = 30
	defaultScreenPx = 16
)

type rect struct{ Left, Top, Right, Bottom int32 }

type msg struct {
	HWnd    windows.Handle
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
	Private uint32
}

type paintStruct struct {
	Hdc       windows.Handle
	Erase     int32
	Paint     rect
	Restore   int32
	IncUpdate int32
	Reserved  [32]byte
}

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   windows.Handle
	Icon       windows.Handle
	Cursor     windows.Handle
	Background windows.Handle
	MenuName   *uint16
	ClassName  *uint16
	IconSmall  windows.Handle
}

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassEx        = user32.NewProc("RegisterClassExW")
	procCreateWindowEx         = user32.NewProc("CreateWindowExW")
	procDefWindowProc          = user32.NewProc("DefWindowProcW")
	procGetMessage             = user32.NewProc("GetMessageW")
	procTranslateMessage       = user32.NewProc("TranslateMessage")
	procDispatchMessage        = user32.NewProc("DispatchMessageW")
	procPostMessage            = user32.NewProc("PostMessageW")
	procShowWindow             = user32.NewProc("ShowWindow")
	procIsWindowVisible        = user32.NewProc("IsWindowVisible")
	procBeginPaint             = user32.NewProc("BeginPaint")
	procEndPaint               = user32.NewProc("EndPaint")
	procInvalidateRect         = user32.NewProc("InvalidateRect")
	procFillRect               = user32.NewProc("FillRect")
	procDrawText               = user32.NewProc("DrawTextW")
	procSetWindowPos           = user32.NewProc("SetWindowPos")
	procGetWindowRect          = user32.NewProc("GetWindowRect")
	procGetClientRect          = user32.NewProc("GetClientRect")
	procPostQuitMessage        = user32.NewProc("PostQuitMessage")
	procDestroyWindow          = user32.NewProc("DestroyWindow")
	procLoadCursor             = user32.NewProc("LoadCursorW")
	procGetDpiForWindow        = user32.NewProc("GetDpiForWindow")
	procAdjustWindowRectEx     = user32.NewProc("AdjustWindowRectEx")
	procAdjustWindowRectExDpi  = user32.NewProc("AdjustWindowRectExForDpi")
	procMonitorFromPoint       = user32.NewProc("MonitorFromPoint")
	procMonitorFromWindow      = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfo         = user32.NewProc("GetMonitorInfoW")
	procSystemParametersInfo   = user32.NewProc("SystemParametersInfoW")
	procSetBkMode              = gdi32.NewProc("SetBkMode")
	procSetTextColor           = gdi32.NewProc("SetTextColor")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procCreateFont             = gdi32.NewProc("CreateFontW")
	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procCreatePen              = gdi32.NewProc("CreatePen")
	procMoveToEx               = gdi32.NewProc("MoveToEx")
	procLineTo                 = gdi32.NewProc("LineTo")
	procGetModuleHandle        = kernel32.NewProc("GetModuleHandleW")
	procRtlMoveMemory          = kernel32.NewProc("RtlMoveMemory")
	procRegisterDeviceNotif    = user32.NewProc("RegisterDeviceNotificationW")

	windowCallback = windows.NewCallback(windowProc)
)

const (
	style   = wsPopup | wsCaption | wsSysMenu
	exStyle = wsExToolWindow | wsExTopmost | wsExNoActivate
)

var state struct {
	mu        sync.Mutex
	devices   []battery.Device
	hwnd      windows.Handle
	callbacks Callbacks

	// Only touched by the window thread.
	theme      palette
	dpi        uint32
	nameFont   uintptr
	levelFont  uintptr
	detailFont uintptr
}

// Callbacks receive events seen by the widget window. The window exists
// even while hidden, and as a top-level window it gets Windows' broadcasts.
type Callbacks struct {
	Visibility     func(visible bool) // the widget was shown or hidden
	DevicesChanged func()             // a device was plugged in or removed
	Resumed        func()             // the PC woke up from sleep
	SettingChanged func()             // a system setting (e.g. the theme) changed

	Curve func(id string) []history.Sample // a device's recent levels
}

// Start creates the widget window (shown if it was visible last time).
func Start(cb Callbacks) {
	state.callbacks = cb
	ready := make(chan struct{})
	go run(ready)
	<-ready
}

// Update refreshes the widget with the latest readings.
func Update(devices []battery.Device) {
	state.mu.Lock()
	state.devices = append([]battery.Device(nil), devices...)
	state.mu.Unlock()
	post(wmAppRefresh)
}

// SetVisible shows or hides the widget.
func SetVisible(visible bool) {
	if visible {
		post(wmAppShow)
	} else {
		post(wmAppHide)
	}
}

// Toggle shows the widget if it is hidden, and hides it otherwise.
func Toggle() { post(wmAppToggle) }

// Close destroys the window and stops its message loop.
func Close() { post(wmAppShutdown) }

func post(message uintptr) {
	state.mu.Lock()
	hwnd := state.hwnd
	state.mu.Unlock()
	if hwnd != 0 {
		procPostMessage.Call(uintptr(hwnd), message, 0, 0)
	}
}

func run(ready chan struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	className, _ := windows.UTF16PtrFromString("UniversalBatteryIconsWidget")
	title, _ := windows.UTF16PtrFromString("Batteries")
	instance, _, _ := procGetModuleHandle.Call(0)
	cursor, _, _ := procLoadCursor.Call(0, idcArrow)
	class := wndClassEx{
		Size:      uint32(unsafe.Sizeof(wndClassEx{})),
		WndProc:   windowCallback,
		Instance:  windows.Handle(instance),
		Cursor:    windows.Handle(cursor),
		ClassName: className,
	}
	if atom, _, err := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		log.Printf("Widget: RegisterClassEx failed: %v", err)
		close(ready)
		return
	}

	hwnd, _, err := procCreateWindowEx.Call(
		exStyle, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)), style,
		0, 0, clientWidth, 120, 0, 0, instance, 0)
	if hwnd == 0 {
		log.Printf("Widget: CreateWindowEx failed: %v", err)
		close(ready)
		return
	}
	h := windows.Handle(hwnd)
	registerHIDNotifications(h)
	setDPI(h, windowDPI(h))
	applyTheme(h)
	resize(h)
	placeInitially(h)

	state.mu.Lock()
	state.hwnd = h
	state.mu.Unlock()
	close(ready)

	if settings.Get().WidgetVisible {
		show(h)
	}

	var m msg
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}

	state.mu.Lock()
	state.hwnd = 0
	state.mu.Unlock()
	procDeleteObject.Call(state.nameFont)
	procDeleteObject.Call(state.levelFont)
	procDeleteObject.Call(state.detailFont)
}

func windowProc(hwnd windows.Handle, message uint32, wParam, lParam uintptr) (result uintptr) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("Widget: window callback panic: %v", r)
			result = 0
		}
	}()
	switch message {
	case wmAppRefresh:
		resize(hwnd)
		procInvalidateRect.Call(uintptr(hwnd), 0, 0)
		return 0
	case wmAppShow:
		show(hwnd)
		return 0
	case wmAppToggle:
		if visible, _, _ := procIsWindowVisible.Call(uintptr(hwnd)); visible != 0 {
			hide(hwnd)
		} else {
			show(hwnd)
		}
		return 0
	case wmAppHide, wmClose:
		hide(hwnd)
		return 0
	case wmAppShutdown:
		procDestroyWindow.Call(uintptr(hwnd))
		return 0
	case wmExitSizeMove:
		savePosition(hwnd)
		return 0
	case wmDpiChanged:
		setDPI(hwnd, uint32(wParam&0xFFFF))
		// lParam points to the suggested window rectangle; copy it out.
		var suggested rect
		procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&suggested)), lParam, unsafe.Sizeof(suggested))
		procSetWindowPos.Call(uintptr(hwnd), 0, uintptr(suggested.Left), uintptr(suggested.Top),
			uintptr(suggested.Right-suggested.Left), uintptr(suggested.Bottom-suggested.Top), swpNoZOrder|swpNoActivate)
		resize(hwnd)
		return 0
	case wmDeviceChange:
		switch wParam {
		case dbtDevArrival, dbtDevRemoved, dbtNodesChanged:
			call(state.callbacks.DevicesChanged)
		}
		return 1
	case wmPowerBcast:
		if wParam == pbtResumeAuto || wParam == pbtResumeSusp {
			call(state.callbacks.Resumed)
		}
		return 1
	case wmSettingChange:
		applyTheme(hwnd)
		call(state.callbacks.SettingChanged)
		return 0
	case wmEraseBkgnd:
		return 1 // everything is painted in wmPaint (no flicker)
	case wmPaint:
		paint(hwnd)
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	result, _, _ = procDefWindowProc.Call(uintptr(hwnd), uintptr(message), wParam, lParam)
	return result
}

// registerHIDNotifications asks Windows for arrival/removal messages about
// HID interfaces (DBT_DEVNODES_CHANGED alone is not sent in every case).
func registerHIDNotifications(hwnd windows.Handle) {
	filter := struct {
		Size       uint32
		DeviceType uint32
		Reserved   uint32
		ClassGUID  windows.GUID
		Name       [1]uint16
	}{
		DeviceType: dbtTypInterface,
		// GUID_DEVINTERFACE_HID
		ClassGUID: windows.GUID{Data1: 0x4D1E55B2, Data2: 0xF16F, Data3: 0x11CF, Data4: [8]byte{0x88, 0xCB, 0x00, 0x11, 0x11, 0x00, 0x00, 0x30}},
	}
	filter.Size = uint32(unsafe.Sizeof(filter))
	if h, _, err := procRegisterDeviceNotif.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&filter)), 0); h == 0 {
		log.Printf("Widget: RegisterDeviceNotification failed: %v", err)
	}
}

func show(hwnd windows.Handle) {
	resize(hwnd)
	procShowWindow.Call(uintptr(hwnd), swShowNoActive)
	procSetWindowPos.Call(uintptr(hwnd), hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	setVisibleSetting(true)
}

func hide(hwnd windows.Handle) {
	if visible, _, _ := procIsWindowVisible.Call(uintptr(hwnd)); visible != 0 {
		savePosition(hwnd)
	}
	procShowWindow.Call(uintptr(hwnd), swHide)
	setVisibleSetting(false)
}

func call(f func()) {
	if f != nil {
		f()
	}
}

func setVisibleSetting(visible bool) {
	if settings.Get().WidgetVisible != visible {
		settings.Update(func(s *settings.Settings) { s.WidgetVisible = visible })
	}
	if state.callbacks.Visibility != nil {
		state.callbacks.Visibility(visible)
	}
}

func windowDPI(hwnd windows.Handle) uint32 {
	if procGetDpiForWindow.Find() == nil {
		if dpi, _, _ := procGetDpiForWindow.Call(uintptr(hwnd)); dpi != 0 {
			return uint32(dpi)
		}
	}
	return baseDPI
}

func scale(v int32) int32 { return v * int32(state.dpi) / baseDPI }

func setDPI(hwnd windows.Handle, dpi uint32) {
	if dpi == 0 {
		dpi = baseDPI
	}
	if state.dpi == dpi && state.nameFont != 0 {
		return
	}
	state.dpi = dpi
	if state.nameFont != 0 {
		procDeleteObject.Call(state.nameFont)
		procDeleteObject.Call(state.levelFont)
		procDeleteObject.Call(state.detailFont)
	}
	state.nameFont = newFont(10, fwNormal)
	state.levelFont = newFont(10, fwSemiBold)
	state.detailFont = newFont(8, fwNormal)
}

func newFont(points int32, weight int) uintptr {
	face, _ := windows.UTF16PtrFromString("Segoe UI")
	height := -points * int32(state.dpi) / 72
	font, _, _ := procCreateFont.Call(uintptr(height), 0, 0, 0, uintptr(weight), 0, 0, 0,
		defaultCharset, 0, 0, cleartypeQual, 0, uintptr(unsafe.Pointer(face)))
	return font
}

// resize fits the window to the number of devices.
func resize(hwnd windows.Handle) {
	state.mu.Lock()
	devices := append([]battery.Device(nil), state.devices...)
	state.mu.Unlock()
	height := int32(rowHeight) // "no device" line
	if len(devices) > 0 {
		height = 0
		now := time.Now()
		curves := false
		for _, d := range devices {
			samples := curveOf(d.ID)
			height += rowHeightFor(d, samples, now)
			curves = curves || hasCurve(samples, now)
		}
		if curves {
			height += detailHeight // the caption under the curves
		}
	}
	// The last row's bottom margin is replaced by the window padding.
	r := rect{Right: scale(clientWidth), Bottom: scale(padding*2 + height - (rowHeight - barOffset - barHeight))}
	if procAdjustWindowRectExDpi.Find() == nil {
		procAdjustWindowRectExDpi.Call(uintptr(unsafe.Pointer(&r)), style, 0, exStyle, uintptr(state.dpi))
	} else {
		procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&r)), style, 0, exStyle)
	}
	procSetWindowPos.Call(uintptr(hwnd), 0, 0, 0, uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top),
		swpNoMove|swpNoZOrder|swpNoActivate)
	keepOnScreen(hwnd)
}

type monitorInfo struct {
	Size    uint32
	Monitor rect
	Work    rect
	Flags   uint32
}

// keepOnScreen moves the window back inside its monitor's work area, e.g.
// when it grew downwards over the taskbar after a device was added.
func keepOnScreen(hwnd windows.Handle) {
	mon, _, _ := procMonitorFromWindow.Call(uintptr(hwnd), monitorNearest)
	if mon == 0 {
		return
	}
	mi := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if ok, _, _ := procGetMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return
	}
	var wr rect
	procGetWindowRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&wr)))
	x, y := wr.Left, wr.Top
	if wr.Right > mi.Work.Right {
		x -= wr.Right - mi.Work.Right
	}
	if wr.Bottom > mi.Work.Bottom {
		y -= wr.Bottom - mi.Work.Bottom
	}
	x, y = max(x, mi.Work.Left), max(y, mi.Work.Top)
	if x != wr.Left || y != wr.Top {
		procSetWindowPos.Call(uintptr(hwnd), 0, uintptr(x), uintptr(y), 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
	}
}

// placeInitially restores the saved position if it is still on a screen,
// otherwise puts the widget in the bottom-right corner of the work area.
func placeInitially(hwnd windows.Handle) {
	var wr rect
	procGetWindowRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&wr)))
	w, h := wr.Right-wr.Left, wr.Bottom-wr.Top

	s := settings.Get()
	if s.WidgetX != nil && s.WidgetY != nil {
		x, y := *s.WidgetX, *s.WidgetY
		pt := uintptr(uint32(x+w/2)) | uintptr(uint32(y+10))<<32
		if mon, _, _ := procMonitorFromPoint.Call(pt, monitorNull); mon != 0 {
			procSetWindowPos.Call(uintptr(hwnd), 0, uintptr(x), uintptr(y), 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
			return
		}
	}
	var work rect
	procSystemParametersInfo.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&work)), 0)
	margin := scale(defaultScreenPx)
	procSetWindowPos.Call(uintptr(hwnd), 0, uintptr(work.Right-w-margin), uintptr(work.Bottom-h-margin), 0, 0,
		swpNoSize|swpNoZOrder|swpNoActivate)
}

func savePosition(hwnd windows.Handle) {
	var wr rect
	procGetWindowRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&wr)))
	x, y := wr.Left, wr.Top
	settings.Update(func(s *settings.Settings) { s.WidgetX, s.WidgetY = &x, &y })
}

func paint(hwnd windows.Handle) {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	defer procEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))

	var client rect
	procGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&client)))
	w, h := client.Right, client.Bottom

	// Draw off-screen, then copy in one go.
	mem, _, _ := procCreateCompatibleDC.Call(hdc)
	bmp, _, _ := procCreateCompatibleBitmap.Call(hdc, uintptr(w), uintptr(h))
	oldBmp, _, _ := procSelectObject.Call(mem, bmp)
	draw(mem, client)
	procBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), mem, 0, 0, srcCopy)
	procSelectObject.Call(mem, oldBmp)
	procDeleteObject.Call(bmp)
	procDeleteDC.Call(mem)
}

// rowHeightFor is a device row's height, taller when it has a detail line or
// a curve.
func rowHeightFor(d battery.Device, samples []history.Sample, now time.Time) int32 {
	height := int32(rowHeight)
	if d.Detail(now) != "" {
		height += detailHeight
	}
	if hasCurve(samples, now) {
		height += curveGap + curveHeight
	}
	return height
}

func curveOf(id string) []history.Sample {
	if state.callbacks.Curve == nil {
		return nil
	}
	return state.callbacks.Curve(id)
}

// drawCurve draws the level over the last days, with a mark at midnight.
func drawCurve(hdc uintptr, box rect, samples []history.Sample, now time.Time) {
	theme := state.theme
	fill(hdc, rect{box.Left, box.Bottom - 1, box.Right, box.Bottom}, theme.track)
	width, height := box.Right-box.Left, box.Bottom-box.Top
	from := now.Add(-history.CurveSpan)
	y, m, d := from.Date()
	for day := 1; ; day++ {
		midnight := time.Date(y, m, d+day, 0, 0, 0, 0, from.Location())
		if !midnight.Before(now) {
			break
		}
		x := box.Left + int32(int64(midnight.Sub(from))*int64(width-1)/int64(history.CurveSpan))
		fill(hdc, rect{x, box.Top, x + 1, box.Bottom}, theme.track)
	}

	thickness := max(scale(2), 1)
	for _, line := range curveLines(samples, now, width, height) {
		color := theme.high
		if line.charging {
			color = theme.charging
		}
		first := line.points[0]
		if len(line.points) == 1 {
			fill(hdc, rect{box.Left + first.x, box.Top + first.y, box.Left + first.x + thickness, box.Top + first.y + thickness}, color)
			continue
		}
		pen, _, _ := procCreatePen.Call(0, uintptr(thickness), color) // PS_SOLID
		old, _, _ := procSelectObject.Call(hdc, pen)
		procMoveToEx.Call(hdc, uintptr(box.Left+first.x), uintptr(box.Top+first.y), 0)
		for _, p := range line.points[1:] {
			procLineTo.Call(hdc, uintptr(box.Left+p.x), uintptr(box.Top+p.y))
		}
		procSelectObject.Call(hdc, old)
		procDeleteObject.Call(pen)
	}
}

func draw(hdc uintptr, client rect) {
	theme := state.theme
	fill(hdc, client, theme.background)
	procSetBkMode.Call(hdc, bkTransparent)
	oldFont, _, _ := procSelectObject.Call(hdc, state.nameFont)
	defer procSelectObject.Call(hdc, oldFont)

	state.mu.Lock()
	devices := append([]battery.Device(nil), state.devices...)
	state.mu.Unlock()

	now := time.Now()
	left, right := scale(padding), client.Right-scale(padding)
	top := scale(padding)
	if len(devices) == 0 {
		procSetTextColor.Call(hdc, theme.text)
		text(hdc, i18n.T("Aucun appareil détecté"), rect{left, top, right, top + scale(textHeight)}, dtLeft)
		return
	}

	curves := false
	for _, d := range devices {
		line := rect{left, top, right, top + scale(textHeight)}
		procSelectObject.Call(hdc, state.nameFont)
		procSetTextColor.Call(hdc, theme.text)
		nameRect := line
		nameRect.Right -= scale(levelTextWidth)
		text(hdc, d.Name, nameRect, dtLeft|dtEndEllipsis)

		level := d.LevelText()
		levelColor := theme.text
		switch {
		case !d.HasLevel():
			level, levelColor = i18n.T("Déconnecté"), theme.offline
		case d.Stale:
			levelColor = theme.muted
		}
		procSelectObject.Call(hdc, state.levelFont)
		procSetTextColor.Call(hdc, levelColor)
		text(hdc, level, line, dtRight)

		bar := rect{left, top + scale(barOffset), right, top + scale(barOffset+barHeight)}
		fill(hdc, bar, theme.track)
		if d.HasLevel() && d.Battery > 0 {
			filled := bar
			filled.Right = bar.Left + (bar.Right-bar.Left)*int32(d.Battery)/100
			color := theme.barColor(d.Battery)
			if d.Charging {
				color = theme.charging
			}
			if d.Stale {
				color = theme.stale
			}
			fill(hdc, filled, color)
		}
		below := bar.Bottom
		if detail := d.Detail(now); detail != "" {
			procSelectObject.Call(hdc, state.detailFont)
			procSetTextColor.Call(hdc, theme.muted)
			y := bar.Bottom + scale(4)
			text(hdc, detail, rect{left, y, right, y + scale(detailHeight)}, dtLeft|dtEndEllipsis)
			below = y + scale(detailHeight)
		}
		samples := curveOf(d.ID)
		if hasCurve(samples, now) {
			y := below + scale(curveGap)
			drawCurve(hdc, rect{left, y, right, y + scale(curveHeight)}, samples, now)
			curves = true
		}
		top += scale(rowHeightFor(d, samples, now))
	}
	if curves {
		procSelectObject.Call(hdc, state.detailFont)
		procSetTextColor.Call(hdc, theme.muted)
		y := top - scale(rowHeight-barOffset-barHeight-curveGap)
		text(hdc, i18n.T("Courbes : 3 derniers jours"), rect{left, y, right, y + scale(detailHeight)}, dtRight)
	}
}

func fill(hdc uintptr, r rect, color uintptr) {
	brush, _, _ := procCreateSolidBrush.Call(color)
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&r)), brush)
	procDeleteObject.Call(brush)
}

func text(hdc uintptr, s string, r rect, align uint32) {
	value, err := windows.UTF16FromString(s)
	if err != nil || len(value) < 2 {
		return
	}
	procDrawText.Call(hdc, uintptr(unsafe.Pointer(&value[0])), uintptr(len(value)-1),
		uintptr(unsafe.Pointer(&r)), uintptr(align|dtVCenter|dtSingleLine))
}

func rgb(r, g, b byte) uintptr {
	return uintptr(uint32(r) | uint32(g)<<8 | uint32(b)<<16)
}
