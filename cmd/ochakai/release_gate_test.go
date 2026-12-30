package main

import (
	"os"
	"slices"
	"testing"

	yaml "go.yaml.in/yaml/v3"
)

// TestNothingIsPublishedUnchecked holds release.yaml to the order that
// makes a release safe: the tagged commit passes everything ci.yaml runs,
// and only then does any job publish. Until v0.35.4 the two started
// together, so a tag on a red commit was an image under `latest` before
// anyone could read the failure — and an image, a release here and a
// version in the module proxy cannot be taken back.
//
// It reads the jobs rather than naming `publish` and `binaries`, because
// the one that would be forgotten is the third.
func TestNothingIsPublishedUnchecked(t *testing.T) {
	type workflow struct {
		On   yaml.Node `yaml:"on"`
		Jobs map[string]struct {
			Uses  string    `yaml:"uses"`
			If    string    `yaml:"if"`
			Needs yaml.Node `yaml:"needs"`
		} `yaml:"jobs"`
	}
	read := func(path string) (w workflow) {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := yaml.Unmarshal(b, &w); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return w
	}

	const gate, ci = "gate", "./.github/workflows/ci.yaml"
	release := read("../../.github/workflows/release.yaml")
	if got := release.Jobs[gate].Uses; got != ci {
		t.Errorf("release.yaml's %s job uses %q, want %s: a release is checked by what checks a pull request", gate, got, ci)
	}
	for name, job := range release.Jobs {
		if name == gate {
			continue
		}
		// needs is a name or a list of them.
		var needs []string
		if job.Needs.Kind == yaml.ScalarNode {
			needs = []string{job.Needs.Value}
		} else if err := job.Needs.Decode(&needs); err != nil && !job.Needs.IsZero() {
			t.Fatalf("release.yaml: %s: needs: %v", name, err)
		}
		if !slices.Contains(needs, gate) {
			t.Errorf("release.yaml: %s does not wait for %s, so it runs on a commit nothing has checked", name, gate)
		}
		// An `if` replaces the default success(), which is what makes a
		// failed gate stop the job at all.
		if job.If != "" {
			t.Errorf("release.yaml: %s has `if: %s`, which can run it after a failed %s", name, job.If, gate)
		}
	}

	callable := false
	on := read("../../.github/workflows/ci.yaml").On
	for _, n := range on.Content {
		callable = callable || n.Value == "workflow_call"
	}
	if !callable {
		t.Error("ci.yaml has no workflow_call trigger, so release.yaml cannot run it")
	}
}
