// Package tray owns the notification-area icon, its tooltip and its menu.
// Every exported function is safe to call from any goroutine.
package tray

import (
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/getlantern/systray"

	"universal-battery-icons/internal/alerts"
	"universal-battery-icons/internal/autostart"
	"universal-battery-icons/internal/battery"
	"universal-battery-icons/internal/config"
	"universal-battery-icons/internal/i18n"
	"universal-battery-icons/internal/logger"
	"universal-battery-icons/internal/notify"
	"universal-battery-icons/internal/settings"
	"universal-battery-icons/internal/widget"
)

const (
	maxDeviceSlots = 8
	// hideAfter is how long a device must be off before its icon is hidden.
	hideAfter = time.Hour
)

var alertThresholds = []int{5, 10, 15, 20, 25, 30, 40, 50}

// chargeLevels lists the charge alert choices; 0 turns it off.
var chargeLevels = []int{0, 70, 80, 90, 100}

// iconStyles lists the looks offered in the menu.
var iconStyles = []struct{ value, label, hint string }{
	{settings.StyleDigits, "Chiffres seuls", "Les plus grands chiffres, sans repère d'appareil"},
	{settings.StyleMarker, "Chiffres et repère", "Un trait pour la souris, deux points pour le casque, trois pour le clavier"},
	{settings.StyleDark, "Chiffres colorés", "Chiffres de la couleur du niveau, sans fond"},
	{settings.StyleGauge, "Symbole et jauge", "Dessin de l'appareil et barre de niveau, sans chiffres"},
}

// iconThemes lists the taskbar colors the icon can be drawn for.
var iconThemes = []struct{ value, label string }{
	{settings.ThemeAuto, "Automatique (suit Windows)"},
	{settings.ThemeLight, "Barre claire (dessin foncé)"},
	{settings.ThemeDark, "Barre sombre (dessin clair)"},
}

// languages lists the interface languages, each under its own name.
var languages = []struct{ value, label string }{
	{i18n.Auto, "Automatique (Windows)"},
	{i18n.French, "Français"},
	{i18n.English, "English"},
}

var (
	mu       sync.Mutex
	renderer *iconRenderer
	devices  []battery.Device
	scanErr  string
	scanned  bool // at least one scan has finished
	light    bool // light taskbar theme

	deviceItems []*systray.MenuItem
	noDevice    *systray.MenuItem
	widgetItem  *systray.MenuItem
	autoItem    *systray.MenuItem
	gradItem    *systray.MenuItem
	whiteItem   *systray.MenuItem
	alertItem   *systray.MenuItem
	alertOff    *systray.MenuItem
	alertItems  []*systray.MenuItem
	devAlerts   []deviceAlert // same order as deviceItems
	remindItem  *systray.MenuItem
	chargeItem  *systray.MenuItem
	chargeItems []*systray.MenuItem // same order as chargeLevels
	perDevItem  *systray.MenuItem
	hideItem    *systray.MenuItem
	offSince    = make(map[string]time.Time) // device ID -> first reading it missed
	logItem     *systray.MenuItem
	styleItems  []*systray.MenuItem // same order as iconStyles
	themeItems  []*systray.MenuItem // same order as iconThemes
	extraIcons  map[int]bool        // extra tray icons currently shown

	updateItem      *systray.MenuItem
	updateRequested = make(chan struct{}, 1)
	checkRequested  = make(chan struct{}, 1)

	restartRequested = make(chan struct{}, 1)

	quit = make(chan struct{})
)

// RestartRequested receives a value when a setting needs a new start.
func RestartRequested() <-chan struct{} { return restartRequested }

// setLanguage saves the interface language. The menu is built once, so the
// app restarts to show it.
func setLanguage(language string) {
	if language == settings.Get().Language {
		return
	}
	settings.Update(func(s *settings.Settings) { s.Language = language })
	select {
	case restartRequested <- struct{}{}:
	default:
	}
}

// UpdateRequested receives a value when the user chooses to install the update.
func UpdateRequested() <-chan struct{} { return updateRequested }

// CheckRequested receives a value when the user asks to look for an update.
func CheckRequested() <-chan struct{} { return checkRequested }

// SetUpdate shows the menu entry that installs a new version.
func SetUpdate(version string) {
	updateItem.SetTitle(fmt.Sprintf(i18n.T("Installer la version %s"), version))
	updateItem.Show()
}

// Init prepares the icon renderer. Call it before systray.Run.
func Init() {
	renderer = newIconRenderer()
	light = lightTaskbar()
}

// Quit is closed when the user chooses "Quitter".
func Quit() <-chan struct{} { return quit }

// Build creates the menu. Call it from systray's onReady callback.
// refresh receives a value when the user asks for a rescan.
func Build(refresh chan<- struct{}) {
	s := settings.Get()
	systray.SetTitle(config.AppName)
	systray.SetOnLeftClick(widget.Toggle)

	mu.Lock()
	setIconLocked()
	systray.SetTooltip(fitTooltip(config.AppName + i18n.T("\nRecherche des appareils…")))
	mu.Unlock()

	noDevice = systray.AddMenuItem(i18n.T("Aucun appareil détecté"), "")
	noDevice.Disable()
	noDevice.Hide()
	for i := 0; i < maxDeviceSlots; i++ {
		item := systray.AddMenuItemCheckbox("", i18n.T("Afficher cet appareil dans l'icône"), false)
		item.Hide()
		deviceItems = append(deviceItems, item)
		onClick(item, func() { selectDevice(i) })
	}

	systray.AddSeparator()

	// Everyday actions stay at the top level, settings are grouped below.
	widgetItem = systray.AddMenuItemCheckbox(i18n.T("Widget flottant"), i18n.T("Afficher la fenêtre des batteries"), s.WidgetVisible)
	onClick(widgetItem, func() { widget.SetVisible(!widgetItem.Checked()) })

	refreshItem := systray.AddMenuItem(i18n.T("Actualiser"), i18n.T("Rechercher les appareils et relire les batteries"))
	onClick(refreshItem, func() {
		select {
		case refresh <- struct{}{}:
		default: // a refresh is already pending
		}
	})

	systray.AddSeparator()
	buildIconMenu(s)
	buildNotificationMenu(s)
	buildOptionsMenu()

	systray.AddSeparator()
	updateItem = systray.AddMenuItem(i18n.T("Installer la mise à jour"), i18n.T("Télécharger la nouvelle version et redémarrer"))
	updateItem.Hide()
	onClick(updateItem, func() {
		select {
		case updateRequested <- struct{}{}:
		default: // already asked
		}
	})
	buildAboutMenu()
	quitItem := systray.AddMenuItem(i18n.T("Quitter"), "")
	var once sync.Once
	onClick(quitItem, func() { once.Do(func() { close(quit) }) })
}

func buildIconMenu(s settings.Settings) {
	menu := systray.AddMenuItem(i18n.T("Icône"), "")

	styleMenu := menu.AddSubMenuItem(i18n.T("Style"), "")
	for _, style := range iconStyles {
		item := styleMenu.AddSubMenuItemCheckbox(i18n.T(style.label), i18n.T(style.hint), s.IconStyle == style.value)
		styleItems = append(styleItems, item)
		onClick(item, func() { setIconStyle(style.value) })
	}

	themeMenu := menu.AddSubMenuItem(i18n.T("Thème"), "")
	for _, theme := range iconThemes {
		item := themeMenu.AddSubMenuItemCheckbox(i18n.T(theme.label), "", s.IconTheme == theme.value)
		themeItems = append(themeItems, item)
		onClick(item, func() { setIconTheme(theme.value) })
	}

	colorMenu := menu.AddSubMenuItem(i18n.T("Couleur"), "")
	gradItem = colorMenu.AddSubMenuItemCheckbox(i18n.T("Selon le niveau"), i18n.T("Rouge → jaune → vert"), s.IconMode == settings.IconGradient)
	whiteItem = colorMenu.AddSubMenuItemCheckbox(i18n.T("Unie (blanche ou noire selon le thème)"), i18n.T("Icône d'une seule couleur, lisible sur une barre des tâches claire ou sombre"), s.IconMode == settings.IconWhite)
	onClick(gradItem, func() { setIconMode(settings.IconGradient) })
	onClick(whiteItem, func() { setIconMode(settings.IconWhite) })

	perDevItem = menu.AddSubMenuItemCheckbox(i18n.T("Une par appareil"), i18n.T("Afficher une icône pour chaque appareil"), s.PerDeviceIcons)
	onClick(perDevItem, togglePerDevice)

	hideItem = menu.AddSubMenuItemCheckbox(i18n.T("Masquer un appareil éteint"), i18n.T("Après plus d'une heure sans réponse"), s.HideOffDevices)
	onClick(hideItem, toggleHideOff)
}

func buildNotificationMenu(s settings.Settings) {
	menu := systray.AddMenuItem(i18n.T("Notifications"), "")

	alertItem = menu.AddSubMenuItem("", i18n.T("Notification Windows quand la batterie est faible"))
	alertOff = alertItem.AddSubMenuItemCheckbox(i18n.T("Désactivées"), "", false)
	onClick(alertOff, func() { setThreshold(0) })
	for _, value := range alertThresholds {
		item := alertItem.AddSubMenuItemCheckbox(fmt.Sprintf("%d %%", value), "", false)
		alertItems = append(alertItems, item)
		onClick(item, func() { setThreshold(value) })
	}
	for i := 0; i < maxDeviceSlots; i++ {
		devAlerts = append(devAlerts, newDeviceAlert(i))
	}
	updateAlertMenu()

	remindItem = menu.AddSubMenuItemCheckbox(i18n.T("Rappel quotidien si toujours faible"), i18n.T("Tant que l'appareil n'est pas rechargé"), !s.NoLowReminder)
	onClick(remindItem, toggleReminder)

	chargeItem = menu.AddSubMenuItem("", i18n.T("Notification quand un appareil en charge atteint ce niveau"))
	for _, value := range chargeLevels {
		label := i18n.T("Désactivée")
		if value > 0 {
			label = fmt.Sprintf("%d %%", value)
		}
		item := chargeItem.AddSubMenuItemCheckbox(label, "", false)
		chargeItems = append(chargeItems, item)
		onClick(item, func() { setChargeLevel(value) })
	}
	updateChargeMenu()
}

func buildOptionsMenu() {
	menu := systray.AddMenuItem(i18n.T("Options"), "")

	autoItem = menu.AddSubMenuItemCheckbox(i18n.T("Lancer au démarrage de Windows"), "", autostart.Enabled())
	onClick(autoItem, toggleAutostart)

	logMenu := menu.AddSubMenuItem(i18n.T("Journal de débogage"), "")
	logItem = logMenu.AddSubMenuItemCheckbox(i18n.T("Activé"), i18n.T("Écrire un journal à côté de l'application"), logger.Enabled())
	onClick(logItem, toggleLog)
	openLog := logMenu.AddSubMenuItem(i18n.T("Ouvrir le journal"), "")
	onClick(openLog, openLogFile)

	languageMenu := menu.AddSubMenuItem("Langue / Language", "")
	current := settings.Get().Language
	for _, language := range languages {
		label := language.label
		if language.value == i18n.Auto {
			label = i18n.T("Automatique (Windows)")
		}
		item := languageMenu.AddSubMenuItemCheckbox(label, "", current == language.value)
		onClick(item, func() { setLanguage(language.value) })
	}

	checkItem := menu.AddSubMenuItem(i18n.T("Rechercher les mises à jour"), i18n.T("Vérifier maintenant s'il existe une nouvelle version"))
	onClick(checkItem, func() {
		select {
		case checkRequested <- struct{}{}:
		default: // already asked
		}
	})
}

func onClick(item *systray.MenuItem, action func()) {
	go func() {
		for range item.ClickedCh {
			action()
		}
	}()
}

// SetDevices publishes a new scan result to the icon, menu, widget and alerts.
func SetDevices(devs []battery.Device) {
	mu.Lock()
	devices = devs
	trackOffLocked(devs, time.Now())
	scanErr = ""
	scanned = true
	refreshLocked()
	mu.Unlock()

	widget.Update(devs)
	alerts.Check(devs, alertOptions())
}

func alertOptions() alerts.Options {
	s := settings.Get()
	return alerts.Options{LowThreshold: s.AlertThreshold, PerDevice: s.DeviceThresholds, ChargeLevel: s.ChargeAlert, Remind: !s.NoLowReminder}
}

// SettingChanged re-reads the taskbar theme after a system setting changed
// and redraws the icon if needed.
func SettingChanged() {
	l := lightTaskbar()
	mu.Lock()
	defer mu.Unlock()
	if l != light {
		light = l
		setIconLocked()
	}
}

func toggleReminder() {
	enable := !remindItem.Checked()
	settings.Update(func(s *settings.Settings) { s.NoLowReminder = !enable })
	if enable {
		remindItem.Check()
	} else {
		remindItem.Uncheck()
	}
}

func setChargeLevel(value int) {
	settings.Update(func(s *settings.Settings) { s.ChargeAlert = value })
	updateChargeMenu()
	mu.Lock()
	devs := devices
	mu.Unlock()
	alerts.Check(devs, alertOptions())
}

func updateChargeMenu() {
	level := settings.Get().ChargeAlert
	if level == 0 {
		chargeItem.SetTitle(i18n.T("Charge : désactivée"))
	} else {
		chargeItem.SetTitle(fmt.Sprintf(i18n.T("Charge : à %d %%"), level))
	}
	for i, item := range chargeItems {
		if chargeLevels[i] == level {
			item.Check()
		} else {
			item.Uncheck()
		}
	}
}

// SetError shows a scan error in the tooltip.
func SetError(err error) {
	mu.Lock()
	scanErr = err.Error()
	scanned = true
	refreshLocked()
	mu.Unlock()
}

// WidgetVisibilityChanged keeps the menu check mark in sync with the widget.
func WidgetVisibilityChanged(visible bool) {
	if widgetItem == nil {
		return
	}
	if visible {
		widgetItem.Check()
	} else {
		widgetItem.Uncheck()
	}
}

func togglePerDevice() {
	enable := !perDevItem.Checked()
	settings.Update(func(s *settings.Settings) { s.PerDeviceIcons = enable })
	if enable {
		perDevItem.Check()
	} else {
		perDevItem.Uncheck()
	}
	mu.Lock()
	refreshLocked()
	mu.Unlock()
}

func toggleHideOff() {
	enable := !hideItem.Checked()
	settings.Update(func(s *settings.Settings) { s.HideOffDevices = enable })
	if enable {
		hideItem.Check()
	} else {
		hideItem.Uncheck()
	}
	mu.Lock()
	refreshLocked()
	mu.Unlock()
}

// trackOffLocked remembers since when each device has not answered.
func trackOffLocked(devs []battery.Device, now time.Time) {
	for _, d := range devs {
		if d.Connected {
			delete(offSince, d.ID)
		} else if _, ok := offSince[d.ID]; !ok {
			since := now
			if !d.Updated.IsZero() {
				since = d.Updated // its last answer
			}
			offSince[d.ID] = since
		}
	}
}

// shownDevices returns the indexes of the devices that may have an icon.
func shownDevices(devs []battery.Device, off map[string]time.Time, hide bool, now time.Time) []int {
	var out []int
	for i, d := range devs {
		since, isOff := off[d.ID]
		if hide && isOff && !d.Connected && now.Sub(since) >= hideAfter {
			continue
		}
		out = append(out, i)
	}
	return out
}

func selectDevice(i int) {
	mu.Lock()
	defer mu.Unlock()
	// With one icon per device there is nothing to choose.
	if i >= len(devices) || settings.Get().PerDeviceIcons {
		return
	}
	id := devices[i].ID
	settings.Update(func(s *settings.Settings) { s.ActiveDevice = id })
	refreshLocked()
}

func setIconStyle(style string) {
	settings.Update(func(s *settings.Settings) { s.IconStyle = style })
	for i, item := range styleItems {
		if iconStyles[i].value == style {
			item.Check()
		} else {
			item.Uncheck()
		}
	}
	mu.Lock()
	setIconLocked()
	mu.Unlock()
}

func setIconTheme(theme string) {
	settings.Update(func(s *settings.Settings) { s.IconTheme = theme })
	for i, item := range themeItems {
		if iconThemes[i].value == theme {
			item.Check()
		} else {
			item.Uncheck()
		}
	}
	mu.Lock()
	setIconLocked()
	mu.Unlock()
}

// lightIcon reports whether to draw the icon for a light taskbar.
func lightIcon(theme string, lightSystem bool) bool {
	return theme == settings.ThemeLight || (theme == settings.ThemeAuto && lightSystem)
}

func setIconMode(mode string) {
	settings.Update(func(s *settings.Settings) { s.IconMode = mode })
	if mode == settings.IconWhite {
		whiteItem.Check()
		gradItem.Uncheck()
	} else {
		gradItem.Check()
		whiteItem.Uncheck()
	}
	mu.Lock()
	setIconLocked()
	mu.Unlock()
}

func setThreshold(value int) {
	settings.Update(func(s *settings.Settings) { s.AlertThreshold = value })
	alerts.Reset()
	updateAlertMenu()
	mu.Lock()
	devs := devices
	mu.Unlock()
	alerts.Check(devs, alertOptions())
}

func updateAlertMenu() {
	threshold := settings.Get().AlertThreshold
	mu.Lock()
	updateDeviceAlertsLocked()
	mu.Unlock()
	if threshold == 0 {
		alertItem.SetTitle(i18n.T("Batterie faible : désactivée"))
		alertOff.Check()
	} else {
		alertItem.SetTitle(fmt.Sprintf(i18n.T("Batterie faible : %d %%"), threshold))
		alertOff.Uncheck()
	}
	for i, item := range alertItems {
		if alertThresholds[i] == threshold {
			item.Check()
		} else {
			item.Uncheck()
		}
	}
}

// deviceAlert is the submenu choosing one device's own alert level.
type deviceAlert struct {
	item   *systray.MenuItem
	values []int // the level each choice stands for; -1 = the general one
	items  []*systray.MenuItem
}

func newDeviceAlert(slot int) deviceAlert {
	a := deviceAlert{item: alertItem.AddSubMenuItem("", i18n.T("Seuil propre à cet appareil"))}
	add := func(label string, value int) {
		item := a.item.AddSubMenuItemCheckbox(label, "", false)
		a.values = append(a.values, value)
		a.items = append(a.items, item)
		onClick(item, func() { setDeviceThreshold(slot, value) })
	}
	add(i18n.T("Comme le réglage général"), -1)
	add(i18n.T("Désactivées"), 0)
	for _, value := range alertThresholds {
		add(fmt.Sprintf("%d %%", value), value)
	}
	// Hidden last: the library cannot give a submenu to a hidden item.
	a.item.Hide()
	return a
}

func setDeviceThreshold(slot, value int) {
	mu.Lock()
	if slot >= len(devices) {
		mu.Unlock()
		return
	}
	id, devs := devices[slot].ID, devices
	settings.Update(func(s *settings.Settings) { s.SetDeviceThreshold(id, value) })
	updateDeviceAlertsLocked()
	mu.Unlock()
	alerts.ResetDevice(id)
	alerts.Check(devs, alertOptions())
}

// updateDeviceAlertsLocked shows one entry per device with its alert level.
func updateDeviceAlertsLocked() {
	thresholds := settings.Get().DeviceThresholds
	for i, a := range devAlerts {
		if i >= len(devices) {
			a.item.Hide()
			continue
		}
		own, ok := thresholds[devices[i].ID]
		title := devices[i].Name + i18n.T(" : ")
		switch {
		case !ok:
			own = -1
			title += i18n.T("réglage général")
		case own == 0:
			title += i18n.T("désactivée")
		default:
			title += fmt.Sprintf("%d %%", own)
		}
		a.item.SetTitle(title)
		for j, item := range a.items {
			if a.values[j] == own {
				item.Check()
			} else {
				item.Uncheck()
			}
		}
		a.item.Show()
	}
}

func toggleAutostart() {
	enable := !autoItem.Checked()
	if err := autostart.Set(enable); err != nil {
		log.Printf("Could not change start with Windows: %v", err)
		return
	}
	if enable {
		autoItem.Check()
	} else {
		autoItem.Uncheck()
	}
}

func toggleLog() {
	enable := !logItem.Checked()
	if err := logger.SetEnabled(enable); err != nil {
		log.Printf("Could not change the debug log: %v", err)
	}
	if logger.Enabled() {
		logItem.Check()
	} else {
		logItem.Uncheck()
	}
}

func openLogFile() {
	path, ok := logger.Path()
	if !ok {
		notify.Show(i18n.T("Journal de débogage"), i18n.T("Aucun journal : cochez d'abord « Activé »."))
		return
	}
	if err := openText(path); err != nil {
		log.Printf("Could not open the log: %v", err)
	}
}

// activeIndex returns the device shown in the icon: the one the user picked
// if it is among the shown ones, otherwise the first of those, or -1.
func activeIndex(devs []battery.Device, shown []int, want string) int {
	for _, i := range shown {
		if devs[i].ID == want {
			return i
		}
	}
	if len(shown) == 0 {
		return -1
	}
	return shown[0]
}

func activeIndexLocked() int {
	s := settings.Get()
	return activeIndex(devices, shownDevices(devices, offSince, s.HideOffDevices, time.Now()), s.ActiveDevice)
}

func refreshLocked() {
	setIconLocked()
	updateDeviceAlertsLocked()

	active := activeIndexLocked()
	if settings.Get().PerDeviceIcons {
		active = -1 // every device has its icon: no check mark
	}
	if len(devices) == 0 {
		noDevice.Show()
	} else {
		noDevice.Hide()
	}
	now := time.Now()
	for i, item := range deviceItems {
		if i >= len(devices) {
			item.Hide()
			continue
		}
		d := devices[i]
		title := deviceLine(d, now)
		item.SetTitle(title)
		if i == active {
			item.Check()
		} else {
			item.Uncheck()
		}
		item.Show()
	}
}

// iconDevices returns the device shown by each tray icon, the main icon
// first; -1 means no device. With one icon per device they follow the scan
// order, so each icon keeps showing the same device.
func iconDevices(shown []int, active int, perDevice bool) []int {
	if !perDevice || len(shown) < 2 {
		return []int{active}
	}
	return shown[:min(len(shown), maxDeviceSlots)]
}

// setIconLocked updates every tray icon and its tooltip.
func setIconLocked() {
	if renderer == nil {
		return
	}
	s := settings.Get()
	now := time.Now()
	visible := shownDevices(devices, offSince, s.HideOffDevices, now)
	shown := iconDevices(visible, activeIndex(devices, visible, s.ActiveDevice), s.PerDeviceIcons)

	key := func(i int) iconKey {
		k := iconKey{style: s.IconStyle, level: -1, mono: s.IconMode == settings.IconWhite, light: lightIcon(s.IconTheme, light)}
		// The gauge style is a picture of the device, even with a single icon.
		if i >= 0 && (s.PerDeviceIcons || s.IconStyle == settings.StyleGauge) {
			k.symbol = symbolFor(devices[i].Kind)
		}
		if i >= 0 && devices[i].HasLevel() {
			k.level = devices[i].Battery
			k.stale = devices[i].Stale
			k.charging = devices[i].Connected && devices[i].Charging
		}
		return k
	}

	systray.SetIcon(renderer.icon(key(shown[0])))
	switch {
	case len(shown) > 1:
		tip := deviceLine(devices[shown[0]], now)
		if scanErr != "" {
			tip = i18n.T("Erreur : ") + scanErr + "\n" + tip
		}
		systray.SetTooltip(fitTooltip(tip))
	case scanned:
		systray.SetTooltip(fitTooltip(tooltipLocked()))
	}

	// An extra icon is numbered after its device, so it keeps its place in
	// the taskbar when another one is hidden.
	used := make(map[int]bool)
	for _, i := range shown[1:] {
		used[i] = true
		systray.SetExtraIcon(uint32(i), renderer.icon(key(i)), fitTooltip(deviceLine(devices[i], now)))
	}
	for n := 1; n < maxDeviceSlots; n++ {
		if extraIcons[n] && !used[n] {
			systray.RemoveExtraIcon(uint32(n))
		}
	}
	extraIcons = used
}

func tooltipLocked() string {
	now := time.Now()
	var lines []string
	if scanErr != "" {
		lines = append(lines, i18n.T("Erreur : ")+scanErr)
	}
	if len(devices) == 0 && scanErr == "" {
		lines = append(lines, i18n.T("Aucun appareil détecté"))
	}
	for _, d := range devices {
		line := deviceLine(d, now)
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// deviceLine formats a device for the menu and tooltip, e.g.
// "Keychron M6 : 45 % (≈ 3 j)".
func deviceLine(d battery.Device, now time.Time) string {
	line := d.Name + i18n.T(" : ") + d.LevelText()
	if detail := d.Detail(now); detail != "" {
		line += " (" + detail + ")"
	}
	return line
}

// fitTooltip trims the text to the 127 UTF-16 units Windows allows.
func fitTooltip(s string) string {
	const max = 127
	if len(utf16.Encode([]rune(s))) <= max {
		return s
	}
	runes := []rune(s)
	for len(utf16.Encode(runes)) > max-1 {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + "…"
}
