# Universal Battery Icons
Portable Windows app that shows the battery level of wireless mice, headsets and keyboards in the system tray.

## ✅ Supported devices
- **Keychron M6** over its 2.4 GHz receiver (Keychron Link, `3434:D026`).
- **SteelSeries Arctis Nova 7** over its 2.4 GHz receiver: original (`1038:2202`, reported in 25 % steps, shown as `~`), 2026 refresh (`1038:22A1`) and Gen 2 (`1038:227E`).
- **Logitech G502 Lightspeed and G502 X** over their Lightspeed receiver or USB cable, through HID++ 2.0. The level is computed from the battery voltage (shown as `~`) unless the mouse gives a percentage. While it charges, the voltage is raised by the charger and cannot give a level: the level from before the charge stays shown until the mouse says it is full or is unplugged. Close Logitech G HUB if it holds the receiver.
- **Logitech G733** over its receiver; level computed from the voltage (`~`), and the level from before the charge is kept while it charges.
- **SteelSeries Arctis 7** over its 2.4 GHz receiver, 2017 (`1038:1260`) and 2019 (`1038:12AD`); no charging indicator is known, so charging is deduced when the level rises by 2 points or more (it can take a few minutes to show, and a headset already at 100 % shows nothing).
- **Razer BlackShark V3** over its 2.4 GHz dongle (`1532:057A`). Asked every 5 minutes; charging is not detected. *Not tested on hardware yet.*
- **Bluetooth devices**: any connected device whose battery level Windows shows in Settings → Bluetooth, such as the Arctis Nova 7 in Bluetooth mode, a Ugreen vertical mouse or an Akko 5075B Plus keyboard. The keyboard, mouse or headset picture comes from the type the device declares to Windows, or else from its name. Charging is not detected. If Windows shows no level for a device, the app cannot either. *Not tested on hardware yet.*

If the Keychron level stays unavailable, close Keychron Launcher and other HID utilities (they can hold the receiver), then click **Actualiser**.

## 📦 How to use
Run `universal-battery-icons.exe`; no installation is needed. Only one copy runs at a time.

At startup and once a day, the app looks for a newer version in [universal-battery-icons](https://github.com/Ralgamaziel/universal-battery-icons). When there is one, a notification says so and the tray menu gets **Installer la version …**: a click downloads it, checks its SHA-256, replaces the executable and restarts. Nothing is installed without that click. **Options → Rechercher les mises à jour** checks right away and shows the result in a notification.

- The tray icon shows the selected device's level (red → yellow → green, or a single color that follows the light/dark taskbar). It is drawn at the exact size the notification area uses, so it stays sharp at any display scaling. Hover it to see every device.
- While a device charges, the icon turns blue and its level shows ⚡; low-battery alerts are paused.
- When a device stops answering (mouse asleep, headset off), its last known level stays shown in gray, with the time of that reading (*hors ligne, il y a 2 h*).
- After a couple of hours of use on battery, the estimated hours of use left are shown (*≈ 30 h d'utilisation*), based on how fast the level went down since the last charge. Time when the device or the PC is off or asleep does not count. The history is kept in `history.json`. Each finished discharge (from one charge to the next) is also kept for a year in `history-cycles.json`, and the latest ones are pooled with the current discharge, so the estimate is available right after a charge and steadier than with one discharge alone.
- Devices are rescanned every minute, right away when a USB device is plugged in or removed, and a few seconds after the PC wakes up. **Actualiser** rescans immediately.
- After sleep, or when a receiver is unplugged and plugged back in, the devices are queried again a few times (after 5, 10, 20 and 30 s) while one does not answer. A device whose receiver is unplugged stays in the list with its last known level (*hors ligne*) for a week.

Tray menu (right click):
- **Device list**: click a device to show it in the tray icon.
- **Widget flottant**: left-click the tray icon to show or hide it (the right click opens the menu). Small always-on-top window with every device, light or dark like your other apps. Drag it by its title bar; its position is remembered. After an hour of readings, each device also gets a curve of its level over the last 3 days (blue while charging, gaps when it was off), kept in `history-curve.json`.
- **Actualiser**: rescans the devices now.
- **Icône**
  - **Style**: large digits only; digits under a mark (one bar for the mouse, two dots for the headset, three for the keyboard); colored digits with no background (default); or a picture of the device above a level bar. Marks appear with one icon per device.
  - **Thème**: the two styles without a background (colored digits, gauge) draw light shapes on a dark taskbar and dark ones on a light taskbar. Automatic follows Windows; you can also force either.
  - **Couleur**: by level, or single color (white on a dark taskbar, black on a light one).
  - **Une par appareil**: one tray icon for each device, any of them opens the menu. Windows may put a new icon in the hidden-icons flyout: drag it to the taskbar to keep it visible.
  - **Masquer un appareil éteint**: after an hour without an answer, a device loses its tray icon (it stays in the menu and the widget) until it comes back.
- **Notifications**
  - **Batterie faible**: Windows notification at or below the chosen level (default 15 %), or off. One notification per device until it is charged above the level again. Each connected device also has its own entry in this menu, to give it a different level or turn its alerts off.
  - **Rappel quotidien si toujours faible** (on by default): while the app runs, a device still at or below its alert level a day later, and not charged, is notified again, even if it has been switched off since. A device charged while switched off is only seen as charged once it is on again.
  - **Charge**: notification when a charging device reaches the chosen level (70, 80, 90 or 100 %, the default), or off. Clicking any notification opens the widget.
- **Options**
  - **Langue / Language**: French or English. By default it follows the Windows display language (French if Windows is in French, English otherwise). The app restarts to apply a change. The menu names on this page are the French ones.
  - **Lancer au démarrage de Windows**: adds the app to your user's startup programs. If you move or rename the executable, run it once from its new place to update the entry.
  - **Journal de débogage**: turns the debug log on or off, and opens it.

- **À propos**: the version, the download page with its release notes, the settings folder, and the licenses of the app and of what it is built with (`licenses.txt`, to regenerate when a dependency changes).

Settings are saved in `%APPDATA%\Universal Battery Icons\settings.json`.

