// Package i18n translates the interface. The texts are written in French in
// the code and looked up in the English table when that language is chosen.
package i18n

import "strings"

// The values of the language setting.
const (
	Auto    = "" // follow Windows
	French  = "fr"
	English = "en"
)

// inEnglish is set once at startup, before any text is shown.
var inEnglish bool

// Init chooses the language from the setting.
func Init(setting string) {
	inEnglish = resolve(setting, windowsLanguages()) == English
}

// resolve returns French or English. Following Windows gives French when the
// preferred display language is French, and English otherwise.
func resolve(setting string, preferred []string) string {
	switch {
	case setting == French || setting == English:
		return setting
	case len(preferred) == 0 || strings.HasPrefix(strings.ToLower(preferred[0]), French):
		return French
	}
	return English
}

// T returns the text in the chosen language.
func T(french string) string {
	if inEnglish {
		if text, ok := english[french]; ok {
			return text
		}
	}
	return french
}
