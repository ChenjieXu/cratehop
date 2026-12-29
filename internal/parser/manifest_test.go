package parser

import (
	"os"
	"strings"
	"testing"
)

func TestManifestCanonicalOrder(t *testing.T) {
	got, err := ParseManifest("\ufeff # example\r\n \nnginx:\r\ndocker.io/library/nginx\nregistry.example.org:5000/org/api:RC1\nnginx:alpine\n")
	if err != nil || got.Duplicates != 1 || len(got.Images) != 3 || got.Issues == nil || len(got.Issues) > 0 {
		t.Fatalf("unusable manifest: %+v %v", got, err)
	}
	for i, want := range []string{"nginx:latest", "registry.example.org:5000/org/api:RC1", "nginx:alpine"} {
		if actual := got.Images[i].FullName(); actual != want {
			t.Errorf("image %d = %q, want %q", i, actual, want)
		}
	}
}

func TestManifestIssues(t *testing.T) {
	got, err := ParseManifest("bad image\n\n  # comment\nredis:7\nnginx@sha256:" + strings.Repeat("a", 64) + "\nhttp://name\n--all\nx:latest # inline")
	if err != nil || len(got.Images) != 1 || len(got.Issues) != 5 {
		t.Fatalf("issues: %+v %v", got, err)
	}
	for i, line := range []int{1, 5, 6, 7, 8} {
		code := "invalid_reference"
		if line == 5 {
			code = "digest_unsupported"
		}
		if issue := got.Issues[i]; issue.Line != line || issue.Code != code {
			t.Errorf("issue %d = %+v", i, issue)
		}
	}
}

func TestManifestResourceLimits(t *testing.T) {
	for _, s := range []string{strings.Repeat("x", MaxManifestBytes+1), "a\xff", strings.Repeat("x\n", 10001)} {
		if _, err := ParseManifest(s); err == nil {
			t.Errorf("accepted invalid input of %d bytes", len(s))
		}
	}
	m, err := ParseManifest("#" + strings.Repeat("a", MaxManifestBytes-1))
	if err != nil || m.Images == nil || len(m.Images) != 0 {
		t.Fatalf("empty at size limit: %+v %v", m, err)
	}
}

func TestExampleManifest(t *testing.T) {
	data, err := os.ReadFile("../../examples/images.txt")
	if err != nil {
		t.Fatal(err)
	}
	m, err := ParseManifest(string(data))
	if err != nil || len(m.Images) != 3 || len(m.Issues) != 0 || m.Duplicates != 1 || m.Images[2].FullName() != "alpine:latest" {
		t.Fatalf("example drift: %+v %v", m, err)
	}
}
