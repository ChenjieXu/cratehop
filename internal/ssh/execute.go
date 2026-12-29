package sshclient

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"golang.org/x/crypto/ssh"
)

const (
	maxOutput     = 4 << 20
	maxDiagnostic = 4096
)

// SSH copies both streams concurrently. Keep draining after overflow so
// the remote command can finish, but never parse a partial image list.
type commandOutput struct {
	buf      bytes.Buffer
	limit    int
	overflow bool
}

func (out *commandOutput) Write(p []byte) (int, error) {
	n := min(len(p), out.limit-out.buf.Len())
	out.buf.Write(p[:n])
	out.overflow = out.overflow || n < len(p)
	return len(p), nil
}

func (out *commandOutput) result(stderr *commandOutput, err error) (string, error) {
	// Successful commands produce machine-readable stdout. Shell warnings
	// must not turn into tags or corrupt the checksum protocol.
	if err != nil && stderr.buf.Len() > 0 {
		return stderr.buf.String(), fmt.Errorf("remote command: %w", err)
	}
	if out.overflow {
		return "", fmt.Errorf("remote output exceeds %d bytes", maxOutput)
	}
	if err != nil {
		diagnostic := out.buf.Bytes()
		return string(diagnostic[:min(len(diagnostic), maxDiagnostic)]), fmt.Errorf("remote command: %w", err)
	}
	return out.buf.String(), nil
}

// Execute returns bounded stdout, or a short diagnostic on failure.
func (c *Client) Execute(cmd string) (string, error) {
	return c.execute(cmd, "")
}

// ExecuteWithInput treats stdin as sensitive. Only stdout can contain a
// successful result, and a failed command must not expose a password echo.
func (c *Client) ExecuteWithInput(cmd, stdinContent string) (string, error) {
	return c.execute(cmd, stdinContent)
}

func (c *Client) execute(cmd, input string) (string, error) {
	session, err := c.client.NewSession()
	if err != nil {
		return "", fmt.Errorf("create SSH session: %w", err)
	}
	defer session.Close()
	stdout := commandOutput{limit: maxOutput}
	stderr := commandOutput{limit: maxDiagnostic}
	session.Stdout = &stdout
	session.Stderr = &stderr
	if input != "" {
		session.Stdin = strings.NewReader(input)
		session.Stderr = io.Discard
	}
	err = session.Run(cmd)
	if input != "" && err != nil {
		if exit, ok := err.(*ssh.ExitError); ok {
			return "", fmt.Errorf("remote command exited with status %d", exit.ExitStatus())
		}
		return "", fmt.Errorf("remote command with sensitive input failed")
	}
	text, err := stdout.result(&stderr, err)
	// Mark exact echoes so a structured reader can reject incomplete output.
	// Keep tags containing a short password as a substring intact.
	if secret := strings.TrimRight(input, "\r\n"); secret != "" && strings.Contains(text, secret) {
		var filtered strings.Builder
		for line := range strings.Lines(text) {
			if strings.TrimRight(line, "\r\n") == secret {
				filtered.WriteString("[redacted]\n")
			} else {
				filtered.WriteString(line)
			}
		}
		text = filtered.String()
	}
	return text, err
}

// ExecuteStream streams an archive to a remote command. Callers own stdin
// and must close or cancel it on return to unblock pending reads if the
// remote process exited before receiving the entire archive.
func (c *Client) ExecuteStream(cmd string, stdin io.Reader) (string, error) {
	session, err := c.client.NewSession()
	if err != nil {
		return "", fmt.Errorf("create SSH session: %w", err)
	}
	defer session.Close()
	pipe, err := session.StdinPipe()
	if err != nil {
		return "", fmt.Errorf("open SSH stdin: %w", err)
	}
	stdout := commandOutput{limit: maxOutput}
	stderr := commandOutput{limit: maxDiagnostic}
	session.Stdout = &stdout
	session.Stderr = &stderr
	if err := session.Start(cmd); err != nil {
		return "", fmt.Errorf("start remote command: %w", err)
	}

	// Announce EOF before closing the pipe, so that even a very fast
	// remote exit after receiving EOF cannot be mistaken for truncation.
	sent := make(chan error, 1)
	go func() {
		_, err := io.Copy(pipe, stdin)
		sent <- err
		pipe.Close()
	}()
	err = session.Wait()
	if err == nil {
		select {
		case inputErr := <-sent:
			if inputErr != nil {
				err = fmt.Errorf("stream archive: %w", inputErr)
			}
		default:
			err = fmt.Errorf("remote command exited before archive was sent: %w", io.ErrUnexpectedEOF)
		}
	}
	return stdout.result(&stderr, err)
}
