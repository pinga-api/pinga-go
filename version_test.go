package pinga

import (
	"regexp"
	"testing"
)

// A tag de release (`v<Version>`) é conferida pelo workflow de release.
func TestVersionIsSemver(t *testing.T) {
	if !regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`).MatchString(Version) {
		t.Fatalf("Version %q não é semver", Version)
	}
}
