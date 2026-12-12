package i18n

import (
	"fmt"
	"strings"
)

// Language is the language used for human-readable CLI output.
type Language string

const (
	German  Language = "de"
	English Language = "en"
)

// Default is used for non-interactive runs when no language was configured.
const Default = German

// Parse accepts the language codes used by the CLI and configuration.
func Parse(value string) (Language, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "de", "deutsch", "german":
		return German, true
	case "en", "english", "englisch":
		return English, true
	default:
		return "", false
	}
}

// Resolve applies CLI > environment > configuration precedence. The bool
// reports whether the language was chosen explicitly by one of those sources.
func Resolve(flagValue, envValue, configured string) (Language, bool, error) {
	for _, value := range []string{flagValue, envValue, configured} {
		if strings.TrimSpace(value) == "" {
			continue
		}
		language, ok := Parse(value)
		if !ok {
			return Default, true, fmt.Errorf("invalid language %q: use de or en", value)
		}
		return language, true, nil
	}
	return Default, false, nil
}

func (l Language) String() string {
	if l == English {
		return string(English)
	}
	return string(German)
}

// DisplayName returns the name shown in the language picker.
func (l Language) DisplayName() string {
	if l == English {
		return "English"
	}
	return "Deutsch"
}

// Translator provides human-readable text for one language. Technical values
// and machine-readable output are never translated.
type Translator struct {
	language Language
}

func New(language Language) *Translator {
	if language != English {
		language = German
	}
	return &Translator{language: language}
}

func (t *Translator) Language() Language {
	if t == nil {
		return Default
	}
	return t.language
}

// T returns the translated message. Placeholders use fmt.Sprintf syntax.
func (t *Translator) T(key string, args ...any) string {
	language := Default
	if t != nil {
		language = t.language
	}
	entry, ok := messages[key]
	if !ok {
		if len(args) == 0 {
			return key
		}
		return formatMessage(key, args...)
	}
	text := entry[language]
	if text == "" {
		text = entry[German]
	}
	if len(args) == 0 {
		return text
	}
	return formatMessage(text, args...)
}

// Kept as a variable so the printf analyzer does not treat translation keys
// as printf format strings.
var formatMessage = fmt.Sprintf

// Has reports whether a key exists in both catalogs.
func Has(key string) bool {
	entry, ok := messages[key]
	return ok && entry[German] != "" && entry[English] != ""
}

var messages = map[string]map[Language]string{
	"common.yes": {German: "ja", English: "yes"},
	"common.no":  {German: "nein", English: "no"},
	"common.on":  {German: "an", English: "on"},
	"common.off": {German: "aus", English: "off"},

	"language.prompt":  {German: "Sprache / Language: [1] Deutsch  [2] English", English: "Language / Sprache: [1] Deutsch  [2] English"},
	"language.invalid": {German: "Bitte 1 für Deutsch oder 2 für English eingeben.", English: "Please enter 1 for Deutsch or 2 for English."},
	"language.current": {German: "Aktuelle Sprache: %s", English: "Current language: %s"},
	"language.saved":   {German: "Sprache gespeichert: %s", English: "Language saved: %s"},
	"language.changed": {German: "Sprache geändert: %s", English: "Language changed: %s"},
	"language.usage":   {German: "Verwendung: crowdnfo-cli language [de|en] [--config PFAD]", English: "Usage: crowdnfo-cli language [de|en] [--config PATH]"},
	"language.select":  {German: "Sprache auswählen: [1] Deutsch  [2] English", English: "Select language: [1] Deutsch  [2] English"},
	"language.action":  {German: "Sprache anzeigen oder ändern", English: "Show or change the language"},
	"language.invalid_value": {
		German:  "Ungültige Sprache / invalid language: %s (erlaubt: de, en)",
		English: "Ungültige Sprache / invalid language: %s (allowed: de, en)",
	},
	"language.save_failed": {
		German:  "Sprache konnte nicht gespeichert werden: %s",
		English: "Could not save the language: %s",
	},
}
