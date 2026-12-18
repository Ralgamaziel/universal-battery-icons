# Universal Battery Icons

[English below](#english)

Application Windows portable qui affiche le niveau de batterie de vos souris, casques et claviers sans fil dans la zone de notification.

## Télécharger

**[Télécharger universal-battery-icons.exe](https://github.com/Ralgamaziel/universal-battery-icons/releases/latest/download/universal-battery-icons.exe)** (dernière version)

Aucune installation : lancez l'exe. Free code signing provided by [SignPath.io](https://signpath.io), certificate by [SignPath Foundation](https://signpath.org) (voir la [politique de signature du code](CODE_SIGNING_POLICY.md)). La signature est en cours de mise en place : tant qu'elle n'est pas active, l'application n'est pas signée et Windows peut afficher un avertissement au premier lancement.

Chaque exe est accompagné de son empreinte SHA-256 (`.sha256`).

## Appareils pris en charge

| Appareil | Connexion | Essayé sur matériel |
| --- | --- | --- |
| Keychron M6 | récepteur 2,4 GHz | oui |
| SteelSeries Arctis Nova 7 (dont Gen 2) | récepteur 2,4 GHz | oui |
| Logitech G502 Lightspeed et G502 X | récepteur Lightspeed ou câble | oui |
| Logitech G733 | récepteur | oui |
| SteelSeries Arctis 7 (2017 et 2019) | récepteur 2,4 GHz | oui |
| Razer BlackShark V3 | dongle 2,4 GHz | non |
| Appareils Bluetooth | Bluetooth | non |

En Bluetooth, tout appareil dont Windows affiche la batterie dans Paramètres > Bluetooth est pris en charge (Arctis Nova 7, souris verticale Ugreen, clavier Akko 5075B Plus…). Si Windows n'affiche pas de niveau, l'application ne peut pas le lire.

## Utilisation

- Une icône indique le niveau de l'appareil choisi ; « Icône → Une par appareil » en affiche une pour chacun.
- Un clic gauche ouvre le widget flottant, un clic droit ouvre le menu (style des icônes, notifications de batterie faible et de charge, démarrage avec Windows).
- Un appareil éteint ou endormi garde son dernier niveau connu, en gris.

## Signature du code
Free code signing provided by [SignPath.io](https://signpath.io), certificate by [SignPath Foundation](https://signpath.org). Voir la [politique de signature du code](CODE_SIGNING_POLICY.md) (*code signing policy*).

## Mises à jour

L'application recherche une nouvelle version au démarrage puis une fois par jour, et vous prévient par une notification. Rien n'est installé sans un clic sur « Installer la version … » dans le menu ; le téléchargement est vérifié par son empreinte SHA-256. « Options → Rechercher les mises à jour » lance la vérification tout de suite.

---

## English

Portable Windows app that shows the battery level of your wireless mice, headsets and keyboards in the notification area.

**[Download universal-battery-icons.exe](https://github.com/Ralgamaziel/universal-battery-icons/releases/latest/download/universal-battery-icons.exe)** (latest version)

No installation: just run the exe. Free code signing provided by [SignPath.io](https://signpath.io), certificate by [SignPath Foundation](https://signpath.org) (see the [code signing policy](CODE_SIGNING_POLICY.md)). Signing is being set up: until it is active the app is not signed and Windows may show a warning on first launch. Each exe comes with its SHA-256 checksum (`.sha256`).

### Supported devices

| Device | Connection | Tested on hardware |
| --- | --- | --- |
| Keychron M6 | 2.4 GHz receiver | yes |
| SteelSeries Arctis Nova 7 (including Gen 2) | 2.4 GHz receiver | yes |
| Logitech G502 Lightspeed and G502 X | Lightspeed receiver or cable | yes |
| Logitech G733 | receiver | yes |
| SteelSeries Arctis 7 (2017 and 2019) | 2.4 GHz receiver | yes |
| Razer BlackShark V3 | 2.4 GHz dongle | no |
| Bluetooth devices | Bluetooth | no |

Over Bluetooth, any device whose battery Windows shows in Settings > Bluetooth is supported (Arctis Nova 7, Ugreen vertical mouse, Akko 5075B Plus keyboard and so on). If Windows shows no level, the app cannot read it.

### Use

- An icon shows the level of the chosen device; "Icon → One per device" shows one for each.
- A left click opens the floating widget, a right click opens the menu (icon style, low battery and charge notifications, start with Windows).
- A device that is off or asleep keeps its last known level, in gray.
- The app is in French or English, following Windows; "Options → Langue / Language" changes it.

### Code signing policy

Free code signing provided by [SignPath.io](https://signpath.io), certificate by [SignPath Foundation](https://signpath.org). See the [code signing policy](CODE_SIGNING_POLICY.md).

### Updates

The app looks for a new version at startup and once a day, and tells you with a notification. Nothing is installed without a click on "Install version …" in the menu; the download is checked against its SHA-256. "Options → Check for updates" checks right away.

---

[Detailed behaviour](DETAILS.md)

## 🛠️ Build from source (Windows)
Prerequisite: Go (version in `go.mod` or newer). No C compiler is needed: The tray library (getlantern/systray) is kept in `third_party/systray` with a few small Windows patches. HID access goes straight through the Windows API, and notifications through the Windows Runtime (no PowerShell). The script runs the tests, installs `goversioninfo` if needed, then builds.

```powershell
powershell -ExecutionPolicy Bypass -File .\build.ps1 -Version 1.3.0
```

The executable is written to `bin\universal-battery-icons.exe`. Without `-Version`, the version in `versioninfo.json` is kept. Run the tests alone with `go test ./...`.

Notifications only appear if Windows notifications are turned on (Settings → System → Notifications).

GitHub builds and tests every push and pull request. Every push to `main` also publishes a release with the exe and its SHA-256, which the app updates from: the version is the latest tag with its patch number raised (`1.11.0` → `1.11.1`). Put `[minor]` or `[major]` in a commit message to raise that number instead, or `[skip release]` in the last commit to build without publishing.

Before a release, add a `## x.y.z` section to `CHANGELOG.md`, with a `### Français` and a `### English` part: it becomes the release notes, and the build fails without it.

A tag pushed by hand still works and sets the version:

```powershell
git tag v1.2.3; git push origin v1.2.3
```

## 🔍 Debug logging
Logging is off by default. Turn it on from the **Journal de débogage** menu, by creating an empty `universal-battery-icons.log` file next to the executable, or with `UNIVERSAL_BATTERY_ICONS_DEBUG=1`. The log is rotated above 1 MB; turning it off keeps it as `universal-battery-icons.log.old`.
