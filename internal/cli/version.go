package cli

import (
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/version"
)

const (
	semverNumber     = `(?:0|[1-9][0-9]*)`
	semverPrerelease = `(?:` + semverNumber + `|[0-9]*[A-Za-z-][0-9A-Za-z-]*)`
)

var (
	semanticVersion = regexp.MustCompile(`^v` + semverNumber + `\.` + semverNumber + `\.` + semverNumber +
		`(?:-` + semverPrerelease + `(?:\.` + semverPrerelease + `)*)?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)
	// Go Git pseudo-versions carry a UTC timestamp and a 12-digit Git revision.
	goPseudoVersion = regexp.MustCompile(`^v[0-9]+\.(?:0\.0-|[0-9]+\.[0-9]+-(?:[0-9A-Za-z.-]+\.)?0\.)([0-9]{14})-([0-9A-Za-z]+)(?:\+incompatible)?$`)
	gitRevision     = regexp.MustCompile(`^[a-f0-9]{7,64}$`)
)

func RunVersion(w io.Writer, args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("version takes no arguments")
	}
	_, err := fmt.Fprintln(w, formatVersion(version.Version, version.Commit))
	return err
}

func formatVersion(buildVersion, commit string) string {
	revision, nixDevelopment := strings.CutPrefix(buildVersion, "git-")
	moduleVersion, dirty := strings.CutSuffix(buildVersion, "+dirty")
	pseudo := goPseudoVersion.FindStringSubmatch(moduleVersion)
	canonicalVersion := semanticVersion.MatchString(moduleVersion)
	if canonicalVersion && !dirty && pseudo == nil {
		return "panepals " + buildVersion
	}
	if !gitRevision.MatchString(commit) {
		commit = ""
		if nixDevelopment {
			commit = revision
		}
		if canonicalVersion && pseudo != nil && len(pseudo[2]) == 12 {
			if _, err := time.Parse("20060102150405", pseudo[1]); err == nil {
				commit = pseudo[2]
			}
		}
	}
	if gitRevision.MatchString(commit) {
		return "panepals dev (" + commit[:7] + ")"
	}
	return "panepals dev (unknown)"
}
