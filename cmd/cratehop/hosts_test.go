package main

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/chenjiexu/cratehop/internal/config"
	"github.com/chenjiexu/cratehop/internal/models"
)

func TestRejectRepeatedHostBeforeSending(t *testing.T) {
	var diag bytes.Buffer
	c := cli{diag: &diag, out: io.Discard, send: func(context.Context, []string, []models.ImageInfo, models.TransferOptions, string) int {
		t.Fatal("repeating --host must not silently send to the last host")
		return 0
	}}
	if c.run(t.Context(), []string{"send", "--host", "first", "--host=other", "--yes", "app"}) != 2 || !strings.Contains(diag.String(), "--also-host") {
		t.Fatalf("missing repeated host diagnostic: %q", &diag)
	}
}

func TestAdditionalHostsRequireExplicitConfirmation(t *testing.T) {
	for _, args := range [][]string{
		{"send", "--also-host", "other", "--yes", "app"},
		{"send", "--host", "lab", "--also-host", "other", "app"},
		{"send", "--host", "lab", "--also-host=", "--yes", "app"},
		{"send", "--host", "lab", "--also-host", "  ", "--yes", "app"},
		{"send", "--host=", "--host", "other", "--yes", "app"},
		{"plan", "--also-host", "lab", "app"},
	} {
		code, _, diag := invoke(t, "", args...)
		if code != 2 || diag == "" {
			t.Errorf("accepted %q: %d %q", args, code, diag)
		}
	}
	code, _, diag := invoke(t, "", "send", "--host", "lab", "--also-host", "b", "--yes", "--retry-file", "private.list", "app")
	if code != 2 || !strings.Contains(diag, "--retry-file") || !strings.Contains(diag, "separately") || strings.Contains(diag, "private.list") {
		t.Fatalf("expected per-host retry guidance, got %d %q", code, diag)
	}
}

func TestAdditionalHostOrder(t *testing.T) {
	calls := 0
	c := cli{diag: io.Discard, out: io.Discard, send: func(_ context.Context, selectors []string, images []models.ImageInfo, opts models.TransferOptions, file string) int {
		calls++
		if strings.Join(selectors, ",") != "lab,second rack,third" || len(images) != 1 || !opts.SkipExisting || file != "" {
			t.Errorf("wrong batch: %v, %v, %+v", selectors, images, opts)
		}
		return 0
	}}
	args := []string{"send", "--also-host", "second rack", "--host", "lab", "--yes", "--also-host=third", "--skip-existing", "app", "app:latest"}
	if code := c.run(t.Context(), args); code != 0 || calls != 1 {
		t.Fatalf("expected one preflight for three targets: code %d, calls %d", code, calls)
	}
}

func TestResolveAllTargetsBeforeSending(t *testing.T) {
	hosts := []models.Host{
		{ID: "a", Name: "lab", Host: "node.example", Port: 22, User: "deploy"},
		{ID: "b", Name: "mirror", Host: "NODE.EXAMPLE.", Port: 22, User: "deploy"},
		{ID: "c", Name: "rack", Host: "node.example", Port: 23, User: "deploy"},
		{ID: "d", Name: "rack", Host: "node.example", Port: 22, User: "other"},
		{ID: "e", Name: "v6", Host: "[::1]", Port: 22, User: "deploy"},
		{ID: "f", Name: "v6-alias", Host: "0:0:0:0:0:0:0:1", Port: 22, User: "deploy"},
		{ID: "g", Name: "bad", Host: " ", Port: 22, User: "deploy"},
	}
	for _, selectors := range [][]string{
		{"lab", "a"},    // same host by name and ID
		{"a", "mirror"}, // equivalent hostname
		{"lab", "c", "missing"},
		{"c", "rack"},  // ambiguous display name
		{"e", "f"},     // equivalent IPv6 addresses
		{"lab", "bad"}, // incomplete endpoint
		{"lab", ""},
	} {
		if ids, err := resolveTargets(hosts, selectors); err == nil || len(ids) != 0 {
			t.Errorf("partial preflight for %v: %v %v", selectors, ids, err)
		}
	}
	ids, err := resolveTargets(hosts, []string{"c", "lab", "d"})
	if err != nil || strings.Join(ids, ",") != "c,a,d" {
		t.Fatalf("different port or user rejected: %v, %v", ids, err)
	}
}

func TestRunTargetsStopsAtFirstFailure(t *testing.T) {
	for _, tc := range []struct {
		name             string
		result, want     int
		cancel           bool
		calls, remaining string
	}{
		{"success", 0, 0, false, "abc", ""},
		{"failed", 1, 1, false, "ab", "1 target(s) not attempted"},
		{"cancelled", 130, 130, false, "ab", "1 target(s) not attempted"},
		{"between hosts", 0, 130, true, "ab", "1 target(s) not attempted"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var diag bytes.Buffer
			c := cli{diag: &diag}
			var calls string
			code := c.runTargets(ctx, []string{"private-a", "private-b", "private-c"}, func(id string) int {
				calls += strings.TrimPrefix(id, "private-")
				if calls != "ab" {
					return 0
				}
				if tc.cancel {
					cancel()
				}
				return tc.result
			})
			if code != tc.want || calls != tc.calls {
				t.Fatalf("code %d, calls %s", code, calls)
			}
			text := diag.String()
			if !strings.Contains(text, "Target 2/3") || strings.Contains(text, "private-") ||
				!strings.Contains(text, tc.remaining) || (tc.want == 0 && strings.Contains(text, "not attempted")) {
				t.Fatalf("unexpected progress %q", text)
			}
		})
	}
}

func TestLaterInvalidHostStopsBeforeDocker(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("APPDATA", dir)
	t.Setenv("DOCKER_HOST", "invalid")
	cfg := &config.Config{Hosts: []models.Host{
		{ID: "a", Name: "private-lab", Host: "private.example", Port: 22, User: "private-user"},
		{ID: "b", Name: "private-mirror", Host: "private.example", Port: 22, User: "private-user"},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	for _, selector := range []string{"private-missing", "private-mirror", "private-lab"} {
		var output bytes.Buffer
		c := cli{diag: &output, out: &output}
		c.send = c.transfer
		code := c.run(t.Context(), []string{"send", "--host", "a", "--yes", "--also-host", selector, "app"})
		if code != 2 || output.Len() == 0 || strings.Contains(output.String(), "private") {
			t.Fatalf("preflight returned %d with diagnostic %q", code, output.String())
		}
	}
}

func TestTargetProgressOnlyForMultipleHosts(t *testing.T) {
	var diag bytes.Buffer
	c := cli{diag: &diag}
	if code := c.runTargets(t.Context(), []string{"a"}, func(string) int { return 1 }); code != 1 || diag.Len() != 0 {
		t.Fatalf("changed single-host output: %d %q", code, &diag)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	code := c.run(ctx, strings.Fields("send --host a --also-host b --yes app"))
	if code != 130 || !strings.Contains(diag.String(), "2 target(s) not attempted") {
		t.Fatalf("missing pre-start cancellation count: %d %q", code, &diag)
	}
}
