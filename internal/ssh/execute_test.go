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
