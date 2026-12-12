package main

import (
	"testing"

	"golang.org/x/mod/zip"
)

// TestModuleZipBuilds runs the check the Go module proxy runs before it
// serves a tag. A tree that fails it publishes a release that `go
// install …@latest` never sees: v0.33.0 shipped internal/domain/nul.go,
// and "nul" is a reserved name on Windows, so the proxy refused the zip
// and @latest stayed on v0.32.0. The tag is permanent; this test is the
// only place the rule shows up before one is pushed.
func TestModuleZipBuilds(t *testing.T) {
	cf, err := zip.CheckDir("../..")
	for _, f := range cf.Invalid {
		t.Errorf("%s: %v", f.Path, f.Err)
	}
	if err != nil && len(cf.Invalid) == 0 {
		t.Fatal(err)
	}
}
