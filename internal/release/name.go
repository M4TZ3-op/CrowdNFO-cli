package release

import (
	"fmt"
	"regexp"
	"strings"

	"crowdnfo-cli/internal/i18n"
)

const MaxNameLength = 500

var allowedNameChars = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

var forbiddenNFONameKeys = map[string]string{
	"mkv":    "release.forbidden.mkv",
	"readme": "release.forbidden.readme",
	"proof":  "release.forbidden.proof",
	"sample": "release.forbidden.sample",
}

// ValidateName enforces the local scene-name policy. CrowdNFO itself allows some of
// these characters, but this tool deliberately only accepts strict release names.
func ValidateName(name string) error {
	return ValidateNameLocalized(name, i18n.New(i18n.English))
}

// ValidateNameLocalized is ValidateName with an error in the selected language.
func ValidateNameLocalized(name string, tr *i18n.Translator) error {
	switch {
	case name == "":
		return fmt.Errorf("%s", tr.T("release.validate.empty"))
	case len(name) > MaxNameLength:
		return fmt.Errorf(tr.T("release.validate.too_long"), MaxNameLength)
	case strings.ContainsAny(name, " \t\r\n"):
		return fmt.Errorf("%s", tr.T("release.validate.whitespace"))
	case !allowedNameChars.MatchString(name):
		return fmt.Errorf("%s", tr.T("release.validate.chars"))
	case strings.HasPrefix(name, ".") || strings.HasSuffix(name, "."):
		return fmt.Errorf("%s", tr.T("release.validate.dot_start"))
	case strings.Contains(name, ".."):
		return fmt.Errorf("%s", tr.T("release.validate.dots"))
	case strings.Trim(name, "._-") == "":
		return fmt.Errorf("%s", tr.T("release.validate.no_alnum"))
	}
	return nil
}

func forbiddenNFOReason(name string) (string, bool) {
	return forbiddenNFOReasonLocalized(name, i18n.New(i18n.English))
}

func forbiddenNFOReasonLocalized(name string, tr *i18n.Translator) (string, bool) {
	key, ok := forbiddenNFONameKeys[strings.ToLower(name)]
	if !ok {
		return "", false
	}
	return tr.T(key), true
}
