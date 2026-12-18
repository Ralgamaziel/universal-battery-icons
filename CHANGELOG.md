# Changelog

Une section `## x.y.z` par version, la plus récente en haut. Elle devient la note de la release, en français puis en anglais : une version sans les deux n'est pas publiée.

## 1.19.2

### Français

- SteelSeries Arctis 7 : la charge s'affiche maintenant (⚡, icône bleue). Le casque ne dit pas s'il charge ; l'application le déduit quand le niveau monte d'au moins 2 points, ce qui peut prendre quelques minutes.
- Logitech G502 et G733 : pendant la charge, le niveau n'est plus faussé. La tension, relevée par le chargeur, faisait afficher 100 % au bout de quelques minutes. Le niveau d'avant la charge reste affiché (« niveau d'avant la charge ») et le vrai niveau revient au débranchement. Le G502 est donné comme chargé quand il le dit lui-même.

### English

- SteelSeries Arctis 7: charging now shows (⚡, blue icon). The headset does not say whether it charges; the app deduces it when the level climbs by 2 points or more, which can take a few minutes.
- Logitech G502 and G733: the level is no longer wrong while charging. The battery voltage, raised by the charger, made the app show 100 % after a few minutes. The level from before the charge stays shown ("level from before the charge") and the real level comes back when unplugged. The G502 counts as charged when it says so itself.

## 1.19.1

### Français

- Les claviers, souris et casques Bluetooth sont reconnus d'après le type qu'ils déclarent à Windows, et plus seulement d'après leur nom : leur dessin s'affiche même pour un modèle au nom inconnu.

### English

- Bluetooth keyboards, mice and headsets are recognized from the type they declare to Windows, not only from their name: their picture shows even for a model with an unknown name.

## 1.19.0

### Français

- Le code de l'application est désormais public. Les mises à jour viennent du dépôt [universal-battery-icons](https://github.com/Ralgamaziel/universal-battery-icons).

### English

- The application's code is now public. Updates come from the [universal-battery-icons](https://github.com/Ralgamaziel/universal-battery-icons) repository.

## 1.18.0

### Français

- Nouveau menu « À propos » : numéro de version, page de téléchargement et notes de version, dossier des réglages, licences.

### English

- New "About" menu: version number, download page and release notes, settings folder, licenses.

## 1.17.0

### Français

- L'application est aussi disponible en anglais : menus, notifications, widget et bulles d'aide.
- La langue suit celle de Windows (français si Windows est en français, anglais sinon).
- Nouveau menu « Options → Langue / Language » pour la choisir ; l'application redémarre pour l'appliquer.

### English

- The app is now available in English: menus, notifications, widget and tooltips.
- The language follows Windows (French if Windows is in French, English otherwise).
- New "Options → Langue / Language" menu to choose it; the app restarts to apply it.

## 1.16.2

### Français

- Nettoyage interne après le changement de nom de l'application.
- Les installations antérieures à la 1.16.0 ne se mettent plus à jour toutes seules : il faut retélécharger l'exe.

### English

- Internal cleanup after the app was renamed.
- Installations older than 1.16.0 no longer update on their own: download the exe again.

## 1.16.1

### Français

- Correction : la mise à jour n'échoue plus quand l'ancien exe est encore utilisé.

### English

- Fix: updating no longer fails when the previous exe is still in use.

## 1.16.0

### Français

- L'application s'appelle désormais Universal Battery Icons. Les réglages, l'historique et le démarrage avec Windows sont conservés.

### English

- The app is now called Universal Battery Icons. Settings, history and start with Windows are kept.

## 1.15.0

### Français

- Nouveaux appareils : Logitech G502 Lightspeed et G502 X, Logitech G733, SteelSeries Arctis 7 (pas encore essayés sur matériel).

### English

- New devices: Logitech G502 Lightspeed and G502 X, Logitech G733, SteelSeries Arctis 7 (not tested on hardware yet).

## 1.14.0

### Français

- Nouvelle option « Options → Rechercher les mises à jour », qui affiche le résultat dans une notification.

### English

- New option "Options → Rechercher les mises à jour" (check for updates), which shows the result in a notification.

## 1.13.0

### Français

- Mise à jour automatique : vérification au démarrage puis chaque jour, installation au clic après contrôle de l'empreinte SHA-256.
- Appareils Bluetooth dont Windows affiche la batterie, et Razer BlackShark V3 en 2,4 GHz (pas encore essayés sur matériel).

### English

- Automatic update: checked at startup and then daily, installed on click after a SHA-256 check.
- Bluetooth devices whose battery Windows shows, and the Razer BlackShark V3 over 2.4 GHz (not tested on hardware yet).
