package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/i9wa4/tmux-panepals/internal/version"
)

func TestRunVersion_WritesOneLine(t *testing.T) {
	var stdout bytes.Buffer
	if err := RunVersion(&stdout, nil); err != nil {
		t.Fatalf("RunVersion: %v", err)
	}
	want := formatVersion(version.Version, version.Commit) + "\n"
	if got := stdout.String(); got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
}

func TestFormatVersion(t *testing.T) {
	cases := []struct {
		name, buildVersion, commit, want string
	}{
		{"release", "v0.29.0", "e1fd76c", "panepals v0.29.0"},
		{"tagged Go module", "v1.2.3", "unknown", "panepals v1.2.3"},
		{"tagged prerelease", "v1.2.3-0.2026-alpha", "unknown", "panepals v1.2.3-0.2026-alpha"},
		{"noncanonical pseudo-version core", "v01.2.3-0.20261228111420-e1fd76c464ba", "unknown", "panepals dev (unknown)"},
		{"noncanonical pseudo-version prerelease", "v1.2.3-01.0.20261228111420-e1fd76c464ba", "unknown", "panepals dev (unknown)"},
		{"development", "dev", "0123456", "panepals dev (0123456)"},
		{"development without revision", "dev", "unknown", "panepals dev (unknown)"},
		{"Nix short revision", "git-0123456", "unknown", "panepals dev (0123456)"},
		{"Go pseudo-version fallback", "v0.28.3-0.20261228111420-e1fd76c464ba", "unknown", "panepals dev (e1fd76c)"},
		{"Go pseudo-version without prior tag", "v0.0.0-20261228111420-e1fd76c464ba", "unknown", "panepals dev (e1fd76c)"},
		{"Go pseudo-version from prerelease", "v0.28.3-rc.1.0.20261228111420-e1fd76c464ba", "unknown", "panepals dev (e1fd76c)"},
		{"known Git revision takes precedence", "v0.28.3-0.20261228111420-e1fd76c464ba", "0123456", "panepals dev (0123456)"},
		{"malformed pseudo-version revision", "v0.0.0-20261228111420-e1fd76c464bz", "unknown", "panepals dev (unknown)"},
		{"malformed pseudo-version timestamp", "v0.0.0-20261328111420-e1fd76c464ba", "unknown", "panepals dev (unknown)"},
		{"dirty Go pseudo-version", "v0.28.3-0.20261228111420-e1fd76c464ba+dirty", "e1fd76c", "panepals dev (e1fd76c)"},
		{"dirty tagged checkout", "v0.29.0+dirty", "e1fd76c", "panepals dev (e1fd76c)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatVersion(tc.buildVersion, tc.commit); got != tc.want {
				t.Fatalf("formatVersion = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRunVersion_RejectsArguments(t *testing.T) {
	var stdout bytes.Buffer

	err := RunVersion(&stdout, []string{"unexpected"})
	if err == nil {
		t.Fatal("RunVersion returned nil error for unexpected argument")
	}
	if !strings.Contains(err.Error(), "version takes no arguments") {
		t.Fatalf("error = %q, want version argument error", err.Error())
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
}
