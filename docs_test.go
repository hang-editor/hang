package hangapi_test

import (
	"os"
	"strings"
	"testing"

	hangapi "github.com/hang-editor/hang"
)

// The docs say which version they describe, and the changelog has an
// entry for it: bumping const version in hang.zirr for a release goes
// with renaming the changelog's "Unreleased" to the version.
func TestDocsNameTheVersion(t *testing.T) {
	version := hangapi.Version
	changelog, err := os.ReadFile("docs/pages/changelog.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(changelog), "\n## "+version+"\n") {
		t.Errorf("docs/pages/changelog.md has no entry \"## %s\" for hang.zirr's version", version)
	}
	index, err := os.ReadFile("docs/pages/index.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(index), "These docs describe hang "+version+" ") {
		t.Errorf("docs/pages/index.md does not say it describes hang %s", version)
	}
}
