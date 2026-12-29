package sshclient

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestCommandOutputLimit(t *testing.T) {
	for _, mode := range []string{"execute", "input", "stream"} {
		t.Run(mode, func(t *testing.T) {
			c := scpClient(t, func(ch ssh.Channel, _ string) error {
				if _, err := io.Copy(io.Discard, ch); err != nil {
					return err
				}
				block := strings.Repeat("x", 5<<20)
				if _, err := io.WriteString(ch, block); err != nil {
					return err
				}
				_, err := io.WriteString(ch.Stderr(), block)
				return err
			})
			var out string
			var err error
			switch mode {
			case "execute":
				out, err = c.Execute("report")
			case "input":
				out, err = c.ExecuteWithInput("report", "secret\n")
			case "stream":
				out, err = c.ExecuteStream("report", strings.NewReader("archive"))
			}
			if err == nil || len(out) > 4096 {
				t.Fatalf("unexpected output length %d; error %v", len(out), err)
			}
		})
	}
}

func TestPasswordEcho(t *testing.T) {
	const secret = "sensitive text"
	for _, fail := range []bool{false, true} {
		c := scpClient(t, func(ch ssh.Channel, _ string) error {
			if _, err := io.Copy(io.MultiWriter(ch.Stderr(), ch), ch); err != nil {
				return err
			}
			if fail {
				ch.SendRequest("exit-status", false, []byte{0, 0, 0, 1})
				ch.Close()
			}
			return nil
		})
		out, err := c.ExecuteWithInput("sudo -S command", secret+"\n")
		if fail != (err != nil) {
			t.Fatalf("unexpected result: %v", err)
		}
		if strings.Contains(fmt.Sprint(out, err, c.logger.GetEntries()), secret) {
			t.Error("leaked echoed credential")
		}
	}
}

type sudoRunner struct {
	prompt string
	calls  []string
	input  string
}

func (s *sudoRunner) Execute(cmd string) (string, error) {
	s.calls = append(s.calls, cmd)
	if !strings.HasPrefix(cmd, "LC_ALL=C sudo -n -- ") {
		return "permission denied", errors.New("access denied")
	}
	if s.prompt != "" {
		return s.prompt, errors.New("exit 1")
	}
	return "done", nil
}
func (s *sudoRunner) ExecuteWithInput(cmd, input string) (string, error) {
	s.calls = append(s.calls, cmd)
	s.input = input
	return "done", nil
}
func TestSudoCredentials(t *testing.T) {
	for _, tc := range []struct {
		prompt, expected string
		ok               bool
	}{
		{"", "", true},
		{"sudo: a password is required\n", "secret\n", true},
		{"sudo: user not allowed", "", false},
		{"docker: permission denied", "", false},
	} {
		s := &sudoRunner{prompt: tc.prompt}
		_, err := RunDocker(s, "docker", "images", "secret", true)
		if (err == nil) != tc.ok || s.input != tc.expected || len(s.calls) < 2 || s.calls[1] != "LC_ALL=C sudo -n -- docker images" {
			t.Errorf("unexpected calls for %q: %v", tc.prompt, s.calls)
		}
	}
}

func TestStreamIgnoresShellWarningsOnSuccess(t *testing.T) {
	c := scpClient(t, func(ch ssh.Channel, _ string) error {
		if _, err := io.Copy(io.Discard, ch); err != nil {
			return err
		}
		if _, err := io.WriteString(ch.Stderr(), strings.Repeat("bash: warning\n", 400000)); err != nil {
			return err
		}
		_, err := io.WriteString(ch, "Loaded image: example")
		return err
	})
	got, err := c.ExecuteStream("docker load", strings.NewReader("archive"))
	if err != nil || got != "Loaded image: example" {
		t.Fatalf("unexpected stream result length %d, error %v", len(got), err)
	}
}

func TestExecuteIgnoresNonfatalWarnings(t *testing.T) {
	c := scpClient(t, func(ch ssh.Channel, _ string) error {
		if _, err := io.WriteString(ch.Stderr(), "locale warning\n"); err != nil {
			return err
		}
		_, err := io.WriteString(ch, "1024\n")
		return err
	})
	out, err := c.Execute("count")
	if err != nil || out != "1024\n" {
		t.Fatalf("unexpected response %q: %v", out, err)
	}
}

// Preserve the distinction between the shell failing to find docker and
// Docker failing to find a blob inside an archive.
type commandExit int

func (e commandExit) Error() string   { return fmt.Sprintf("exit status %d", int(e)) }
func (e commandExit) ExitStatus() int { return int(e) }

type dockerPathRunner struct {
	sudoRunner
	diagnostic string
	exit       commandExit
}

func (r *dockerPathRunner) Execute(cmd string) (string, error) {
	r.calls = append(r.calls, cmd)
	switch {
	case strings.HasPrefix(cmd, "for p in "):
		return "/usr/local/bin/docker\n", nil
	case strings.HasPrefix(cmd, "/usr/local/bin/docker "):
		return "loaded", nil
	default:
		return r.diagnostic, fmt.Errorf("remote command: %w", r.exit)
	}
}

func TestDockerPathFallbackOnlyForMissingExecutable(t *testing.T) {
	for _, test := range []struct {
		exit       commandExit
		diagnostic string
		calls      int
	}{
		{1, "Error response from daemon: blob not found", 1},
		{127, "sh: docker: not found", 3},
	} {
		r := &dockerPathRunner{exit: test.exit, diagnostic: test.diagnostic}
		out, err := RunDocker(r, "docker", "load -i /tmp/archive.tar", "", false)
		if len(r.calls) != test.calls {
			t.Errorf("exit %d: expected %d calls, got %v", test.exit, test.calls, r.calls)
		}
		if test.exit == 1 && (!errors.Is(err, test.exit) || out != test.diagnostic) {
			t.Errorf("original load failure lost: %q %v", out, err)
		}
		if test.exit == 127 && (err != nil || out != "loaded") {
			t.Errorf("missing executable fallback: %q %v", out, err)
		}
	}
}

// A redacted line can also be a real repository and tag. Do not silently
// remove it from an otherwise valid inventory.
type sudoInventory struct {
	*sudoRunner
	client *Client
}

func (s sudoInventory) ExecuteWithInput(cmd, input string) (string, error) {
	return s.client.ExecuteWithInput(cmd, input)
}

func TestSudoInventoryRejectsRedactedTag(t *testing.T) {
	c := scpClient(t, func(ch ssh.Channel, _ string) error {
		if _, err := io.Copy(ch, ch); err != nil {
			return err
		}
		_, err := io.WriteString(ch, "nginx:latest\n")
		return err
	})
	runner := sudoInventory{&sudoRunner{prompt: "sudo: a password is required"}, c}
	tags, err := ImageTags(runner, "docker", "alpine:latest", true)
	if err == nil || tags != nil || strings.Contains(err.Error(), "alpine") {
		t.Fatal("expected an error with no partial results or sensitive data")
	}
}
