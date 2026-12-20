package scaffold

import (
	"regexp"
	"strings"
)

// maxChangelogBytes caps the CHANGELOG.md read from a release tarball.
const maxChangelogBytes = 1 << 20

// changelogHeading matches a release heading of vogel's CHANGELOG.md:
// "## [0.35.0] — 2026-12-20".
var changelogHeading = regexp.MustCompile(`^## \[(\d+\.\d+\.\d+[^\]]*)\]`)

// ChangelogBetween returns the sections of a Keep a Changelog file for the
// releases newer than from and up to to (both vX.Y.Z), newest first, as
// they appear in the file. Unreleased and other headings are left out.
func ChangelogBetween(data []byte, from, to string) string {
	var out []string
	keep := false
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.HasPrefix(line, "## ") {
			keep = false
			if m := changelogHeading.FindStringSubmatch(line); m != nil {
				v := "v" + m[1]
				after, err1 := CompareVersions(v, from)
				upTo, err2 := CompareVersions(v, to)
				keep = err1 == nil && err2 == nil && after > 0 && upTo <= 0
			}
		}
		if keep {
			out = append(out, line)
		}
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
