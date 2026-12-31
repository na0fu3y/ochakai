package apiclient

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// fakeGcloud puts a gcloud on the PATH that answers with script.
func fakeGcloud(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gcloud"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestGcloudProject(t *testing.T) {
	for name, c := range map[string]struct{ script, want string }{
		"set":     {`[ "$*" = "config get-value project" ] && echo my-project`, "my-project"},
		"not set": {`echo "(unset)" >&2; echo`, ""},
		"failed":  {`echo my-project; exit 1`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			fakeGcloud(t, c.script)
			if got := GcloudProject(context.Background()); got != c.want {
				t.Errorf("project = %q, want %q", got, c.want)
			}
		})
	}
	t.Run("no gcloud", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		if got := GcloudProject(context.Background()); got != "" {
			t.Errorf("project = %q, want none", got)
		}
	})
}
