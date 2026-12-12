package i18n

import (
	"regexp"
	"testing"
)

func TestCatalogHasBothLanguages(t *testing.T) {
	if len(messages) < 100 {
		t.Fatalf("catalog has only %d entries", len(messages))
	}
	for key, entry := range messages {
		if entry[German] == "" || entry[English] == "" {
			t.Errorf("translation %q is incomplete: %+v", key, entry)
		}
		if !Has(key) {
			t.Errorf("Has(%q) = false", key)
		}
	}
}

func TestTranslationsKeepPlaceholders(t *testing.T) {
	verb := regexp.MustCompile(`%[a-zA-Z]`)
	for key, entry := range messages {
		german := verb.FindAllString(entry[German], -1)
		english := verb.FindAllString(entry[English], -1)
		if len(german) != len(english) {
			t.Errorf("translation %q has different placeholder counts: de=%v en=%v", key, german, english)
			continue
		}
		for i := range german {
			if german[i] != english[i] {
				t.Errorf("translation %q has different placeholders: de=%v en=%v", key, german, english)
				break
			}
		}
	}
}

func TestResolvePrecedence(t *testing.T) {
	language, explicit, err := Resolve("en", "de", "de")
	if err != nil || !explicit || language != English {
		t.Fatalf("flag precedence = %v, %v, %v", language, explicit, err)
	}
	language, explicit, err = Resolve("", "en", "de")
	if err != nil || !explicit || language != English {
		t.Fatalf("env precedence = %v, %v, %v", language, explicit, err)
	}
	language, explicit, err = Resolve("", "", "en")
	if err != nil || !explicit || language != English {
		t.Fatalf("config precedence = %v, %v, %v", language, explicit, err)
	}
	language, explicit, err = Resolve("", "", "")
	if err != nil || explicit || language != Default {
		t.Fatalf("default = %v, %v, %v", language, explicit, err)
	}
	if _, _, err := Resolve("fr", "", ""); err == nil {
		t.Fatal("invalid language accepted")
	}
}

func TestTranslatorOutput(t *testing.T) {
	german := New(German)
	english := New(English)
	if german.T("dashboard.title") != "CrowdNFO Dashboard" || english.T("dashboard.title") != "CrowdNFO Dashboard" {
		t.Fatal("dashboard title translation changed")
	}
	if german.T("app.result_ok") != "Ergebnis: OK" {
		t.Errorf("German result = %q", german.T("app.result_ok"))
	}
	if english.T("app.result_ok") != "Result: OK" {
		t.Errorf("English result = %q", english.T("app.result_ok"))
	}
	if got := english.T("start.overview_failed", "boom"); got != "Could not load the overview: boom" {
		t.Errorf("formatted translation = %q", got)
	}
	if got := english.T("does.not.exist"); got != "does.not.exist" {
		t.Errorf("missing key = %q", got)
	}
}
