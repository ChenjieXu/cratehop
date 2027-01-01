package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/chenjiexu/cratehop/internal/events"
	"github.com/chenjiexu/cratehop/internal/models"
)

func invoke(t *testing.T, input string, args ...string) (int, string, string) {
	t.Helper()
	var out, diag bytes.Buffer
	c := cli{in: strings.NewReader(input), out: &out, diag: &diag}
	code := c.run(t.Context(), args)
	return code, out.String(), diag.String()
}

func TestHelpAndVersion(t *testing.T) {
	for _, args := range [][]string{{}, {"help"}, {"--help"}, {"version"}, {"--version"}, {"send", "--help"}, {"plan", "--help"}} {
		if code, out, diag := invoke(t, "", args...); code != 0 || out == "" || diag != "" {
			t.Errorf("%q => %d %q %q", args, code, out, diag)
		}
	}
}

func TestOfflinePlan(t *testing.T) {
	t.Setenv("DOCKER_HOST", "invalid")
	text := "nginx\nregistry:5000/app:1\nnginx\n"
	path := filepath.Join(t.TempDir(), "images.txt")
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"plan", "--file", path, "--json"}, {"plan", "--file", "-", "--json"}, {"plan", "--json", "nginx", "registry:5000/app:1", "nginx"}} {
		code, out, diag := invoke(t, text, args...)
		var got struct {
			Images     []string
			Duplicates int
			Issues     []any
		}
		if err := json.Unmarshal([]byte(out), &got); err != nil || code != 0 || diag != "" || strings.Join(got.Images, ",") != "nginx:latest,registry:5000/app:1" || got.Duplicates != 1 || got.Issues == nil || len(got.Issues) != 0 {
			t.Errorf("%q => %d %q %q", args, code, out, diag)
		}
	}
}

func TestPlanRejectsInvalid(t *testing.T) {
	code, out, diag := invoke(t, "nginx\nBAD!NAME\n", "plan", "--file", "-", "--json")
	if code != 2 || !strings.Contains(out, `"line":2`) || !strings.Contains(out, "invalid_reference") || strings.Contains(out+diag, "BAD!NAME") {
		t.Errorf("bad issue %d %q %q", code, out, diag)
	}
	for _, input := range []string{"", strings.Repeat("a", 1<<20+1)} {
		if code, _, _ := invoke(t, input, "plan", "--file", "-"); code != 2 {
			t.Errorf("accepted invalid input of length %d", len(input))
		}
	}
}

func TestSendGuard(t *testing.T) {
	for _, flags := range []string{"", "--yes=false", "--yes --stream --resume", "--yes --stream --sudo", "--yes --concurrency 11", "--yes --concurrency 0", "--yes --remote-path relative", "--yes --file -", "--yes --badflag"} {
		args := append([]string{"send", "--host", "lab"}, strings.Fields(flags)...)
		args = append(args, "nginx")
		code, _, diag := invoke(t, "", args...)
		if code != 2 || diag == "" {
			t.Errorf("unsafe send %q => %d %q", flags, code, diag)
		}
	}
	for _, text := range []string{"", "nginx\nBAD!NAME"} {
		if code, _, _ := invoke(t, text, "send", "--yes", "--host", "lab", "--file", "-"); code != 2 {
			t.Error("accepted invalid manifest")
		}
	}
}

func TestSendOptions(t *testing.T) {
	var called bool
	var out bytes.Buffer
	c := cli{out: &out, diag: &out, send: func(ctx context.Context, hosts []string, images []models.ImageInfo, opts models.TransferOptions, _ string) int {
		called = true
		if len(hosts) != 1 || hosts[0] != "lab" || len(images) != 1 || images[0].FullName() != "nginx:latest" || !opts.Compress || !opts.Resume || opts.Stream || opts.UseSudo || !opts.SkipExisting || opts.Concurrency != 4 || !opts.CleanupAfterLoad {
			t.Errorf("unexpected transfer options: %+v", opts)
		}
		return 130
	}}
	code := c.run(t.Context(), strings.Fields("send --host lab --yes --resume --gzip --skip-existing --concurrency 4 nginx nginx"))
	if !called || code != 130 {
		t.Fatalf("send: %d %v", code, &out)
	}
}

func TestHostSelection(t *testing.T) {
	hosts := []models.Host{{ID: "abc", Name: "one"}, {ID: "def", Name: "two"}, {ID: "ghi", Name: "two"}}
	for arg, want := range map[string]string{"abc": "abc", "one": "abc", "two": "", "missing": "", "def": "def", "": ""} {
		if got := hostID(hosts, arg); got != want {
			t.Errorf("%q = %q", arg, got)
		}
	}
	hosts[2].ID = "abc"
	if got := hostID(hosts, "one"); got != "" {
		t.Errorf("selected duplicate ID %q", got)
	}
}

func TestRestrictedOutput(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("APPDATA", dir)
	t.Setenv("DOCKER_HOST", "tcp://private.invalid:2375")
	base := filepath.Join(dir, ".config")
	if runtime.GOOS == "darwin" {
		base = filepath.Join(dir, "Library", "Application Support")
	} else if runtime.GOOS == "windows" {
		base = dir
	}
	cfg := filepath.Join(base, "docker-mover", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(cfg), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, []byte("hosts:\n  - id: abc\n    name: lab\n    host: private.invalid\n    user: privateuser\n    keyPath: privatekey\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"hosts", "doctor"} {
		code, out, diag := invoke(t, "", cmd)
		if strings.Contains(out+diag, "private") || strings.Contains(out+diag, dir) {
			t.Errorf("leaked private details in %s", cmd)
		}
		if cmd == "hosts" && (code != 0 || !strings.Contains(out, "abc") || !strings.Contains(out, "lab")) {
			t.Error("hosts missing")
		}
		if cmd == "doctor" && (code != 1 || strings.Contains(out+diag, "lab") || strings.Contains(out+diag, "abc")) {
			t.Error("doctor should skip non-local Docker")
		}
	}
	if err := os.WriteFile(cfg, []byte("hosts: privatevalue"), 0600); err != nil {
		t.Fatal(err)
	}
	code, out, diag := invoke(t, "", "hosts")
	if code != 1 || strings.Contains(out+diag, "privatevalue") {
		t.Errorf("invalid config: %d %q %q", code, out, diag)
	}
}

func TestResultCodes(t *testing.T) {
	for _, tc := range []struct {
		summary events.TaskCompletedData
		want    int
	}{
		{events.TaskCompletedData{CompletedImages: 1, SkippedImages: 1}, 0},
		{events.TaskCompletedData{CompletedImages: 1, FailedImages: 1}, 1},
		{events.TaskCompletedData{CancelledImages: 1}, 130},
	} {
		var out bytes.Buffer
		c := cli{out: &out}
		if code := c.summary(tc.summary); code != tc.want || out.Len() == 0 {
			t.Errorf("summary %v exited %d", tc.summary, code)
		}
	}
}

func TestCancelledBatchNeverStarts(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	c := cli{out: io.Discard, diag: io.Discard, send: func(context.Context, []string, []models.ImageInfo, models.TransferOptions, string) int {
		t.Fatal("send started")
		return 0
	}}
	if code := c.run(ctx, strings.Fields("send --host lab --yes nginx")); code != 130 {
		t.Fatalf("cancelled batch exited %d", code)
	}
}

func TestReporterHidesRemoteDetails(t *testing.T) {
	var buf bytes.Buffer
	r := reporter{out: &buf}
	r.EmitTaskFailed(events.TaskFailedData{ImageName: "nginx:latest", Error: "SSH host key verification failed for secret.example"})
	if strings.Contains(buf.String(), "secret") || !strings.Contains(buf.String(), "host key") {
		t.Errorf("unexpected diagnostic %q", buf.String())
	}
}

func TestOneImagePerArgument(t *testing.T) {
	for _, arg := range []string{"alpine\nredis", "alpine\r\nredis", "\rredis", " # comment", "\ufeff#comment", "\n#comment\nredis", " ", ""} {
		var diag bytes.Buffer
		c := cli{out: io.Discard, diag: &diag, send: func(context.Context, []string, []models.ImageInfo, models.TransferOptions, string) int {
			t.Errorf("started transfer for invalid argument %q", arg)
			return 0
		}}
		if got := c.run(t.Context(), []string{"send", "--host", "lab", "--yes", arg, "nginx"}); got != 2 {
			t.Errorf("send %q returned %d", arg, got)
		}
		if got := c.run(t.Context(), []string{"plan", arg, "nginx"}); got != 2 {
			t.Errorf("plan %q returned %d", arg, got)
		}
	}
}

func TestSendMultilineFileAndStdin(t *testing.T) {
	const data = "# example\r\nredis\r\nnginx:alpine\n"
	path := filepath.Join(t.TempDir(), "images.txt")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{path, "-"} {
		called := false
		c := cli{in: strings.NewReader(data), out: io.Discard, diag: io.Discard, send: func(_ context.Context, _ []string, images []models.ImageInfo, _ models.TransferOptions, _ string) int {
			called = true
			if len(images) != 2 || images[0].FullName() != "redis:latest" || images[1].FullName() != "nginx:alpine" {
				t.Errorf("unexpected manifest %+v", images)
			}
			return 0
		}}
		if code := c.run(t.Context(), []string{"send", "--host", "lab", "--yes", "--file", source}); !called || code != 0 {
			t.Errorf("failed file transfer %q, code %d", source, code)
		}
	}
}

func TestSendRejectsSeparatedBooleans(t *testing.T) {
	for _, flag := range []string{"--yes", "--stream", "--resume", "--gzip", "--skip-existing", "--keep-archive", "--sudo", "-sudo"} {
		for _, arg := range []string{"false", "FALSE", "0", "1", "true", " false ", "\ufefffalse", "yes", "no", "off", "on", "f", "t"} {
			var diag bytes.Buffer
			c := cli{diag: &diag, out: io.Discard, send: func(context.Context, []string, []models.ImageInfo, models.TransferOptions, string) int {
				t.Errorf("sent images after %s %s", flag, arg)
				return 0
			}}
			args := []string{"send", "--host", "lab"}
			if flag != "--yes" {
				args = append(args, "--yes")
			}
			args = append(args, flag, arg, "alpine")
			if got := c.run(t.Context(), args); got != 2 || !strings.Contains(diag.String(), flag) {
				t.Errorf("send %s %q: got %d %q", flag, arg, got, diag.String())
			}
		}
	}
}

func TestSendExplicitBooleansAndImageNames(t *testing.T) {
	for _, tc := range []struct {
		args, image string
		sudo        bool
	}{
		{"--host lab --yes -- false", "false:latest", false},
		{"--host lab --yes --sudo=false alpine", "alpine:latest", false},
		{"--host lab --yes --sudo=true off", "off:latest", true},
		{"--host lab --yes --sudo false:v2", "false:v2", true},
		{"--host lab --yes --gzip team/off", "team/off:latest", false},
		{"--yes --host sudo no", "no:latest", false},
	} {
		c := cli{out: io.Discard, diag: io.Discard, send: func(_ context.Context, _ []string, images []models.ImageInfo, opts models.TransferOptions, _ string) int {
			if len(images) != 1 || images[0].FullName() != tc.image || opts.UseSudo != tc.sudo {
				t.Errorf("unexpected send for %s", tc.args)
			}
			return 0
		}}
		if got := c.run(t.Context(), strings.Fields("send "+tc.args)); got != 0 {
			t.Errorf("rejected %s: %d", tc.args, got)
		}
	}
}

func TestReporterInventoryFailure(t *testing.T) {
	var buf bytes.Buffer
	c := cli{out: io.Discard, diag: &buf}
	if c.summary(events.TaskCompletedData{FailedImages: 10000, InventoryError: "remote inventory unavailable: private.example"}) != 1 {
		t.Fatal("blocked batch must fail")
	}
	if !strings.Contains(buf.String(), "Check remote Docker access. No images were sent.") || strings.Contains(buf.String(), "private.example") {
		t.Errorf("unexpected inventory diagnostic: %q", buf.String())
	}
}

func TestPlanBooleanSyntax(t *testing.T) {
	if code, out, diag := invoke(t, "", "plan", "--json", "false", "nginx"); code != 2 || out != "" || !strings.Contains(diag, "--json=false") {
		t.Fatalf("ambiguous plan: %d %q %q", code, out, diag)
	}
	for _, args := range [][]string{{"plan", "--json", "--", "false"}, {"plan", "--json=false", "false"}} {
		if code, out, diag := invoke(t, "", args...); code != 0 || !strings.Contains(out, "false:latest") || diag != "" {
			t.Errorf("explicit plan %q: %d %q %q", args, code, out, diag)
		}
	}
}

func TestBatchRejectsEmptyOrRepeatedFile(t *testing.T) {
	for _, prefix := range [][]string{{"plan"}, {"send", "--host", "lab", "--yes"}} {
		for _, inputs := range [][]string{{"--file=", "alpine"}, {"--file", "first.txt", "--file", "-"}} {
			var diag bytes.Buffer
			c := cli{in: strings.NewReader("nginx"), out: io.Discard, diag: &diag, send: func(context.Context, []string, []models.ImageInfo, models.TransferOptions, string) int {
				t.Fatal("unexpected transfer")
				return 0
			}}
			if code := c.run(t.Context(), append(prefix, inputs...)); code != 2 || !strings.Contains(diag.String(), "--file") {
				t.Errorf("%q %q: %d %q", prefix, inputs, code, &diag)
			}
		}
	}
}

func TestReporterExplainsUploadFailuresWithoutRemoteDetails(t *testing.T) {
	for _, tc := range []struct{ message, hint string }{
		{"upload file: scp handshake: EOF", "scp"},
		{"upload file: scp header (code 1): private path", "directory"},
		{"verified upload: command failed (sha256sum or shasum required)", "sha256sum"},
		{"verified upload: resume directory busy", "active"},
		{"verified upload: exit status 1 (archive checksum mismatch)", "verification failed"},
		{"verified upload: exit status 1 (unsafe resume directory)", "directory"},
	} {
		t.Run(tc.hint, func(t *testing.T) {
			var buf bytes.Buffer
			r := reporter{out: &buf}
			r.EmitTaskFailed(events.TaskFailedData{ImageName: "alpine:latest", Error: tc.message + " private.example"})
			if strings.Contains(buf.String(), "private") || !strings.Contains(buf.String(), tc.hint) {
				t.Errorf("unexpected diagnostic %q", buf.String())
			}
		})
	}
}
