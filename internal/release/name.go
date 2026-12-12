package release

import (
	"fmt"
	"regexp"
	"strings"
)

const MaxNameLength = 500

var allowedNameChars = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

var forbiddenNFONames = map[string]string{
	"mkv":    "mkv.nfo is a media player metadata file, not a release NFO",
	"readme": "readme.nfo is not a release NFO",
	"proof":  "proof.nfo is not a release NFO",
	"sample": "sample.nfo is not a release NFO",
}

// ValidateName enforces the local scene-name policy. CrowdNFO itself allows some of
// these characters, but this tool deliberately only accepts strict release names.
func ValidateName(name string) error {
	switch {
	case name == "":
		return fmt.Errorf("release name is empty")
	case len(name) > MaxNameLength:
		return fmt.Errorf("release name is longer than %d characters", MaxNameLength)
	case strings.ContainsAny(name, " \t\r\n"):
		return fmt.Errorf("release name contains whitespace (local policy: release names must not contain spaces)")
	case !allowedNameChars.MatchString(name):
		return fmt.Errorf("release name contains characters outside A-Z a-z 0-9 . _ -")
	case strings.HasPrefix(name, ".") || strings.HasSuffix(name, "."):
		return fmt.Errorf("release name must not start or end with a dot")
	case strings.Contains(name, ".."):
		return fmt.Errorf("release name must not contain consecutive dots")
	case strings.Trim(name, "._-") == "":
		return fmt.Errorf("release name contains no alphanumeric characters")
	}
	return nil
}

func forbiddenNFOReason(name string) (string, bool) {
	reason, ok := forbiddenNFONames[strings.ToLower(name)]
	return reason, ok
}
