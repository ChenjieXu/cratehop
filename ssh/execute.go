package sshclient

import (
	"bytes"
	"fmt"
	"io"
)

// Execute runs a command on the remote server and returns the combined output.
func (c *Client) Execute(cmd string) (string, error) {
	c.logger.Debug("Executing command: %s", cmd)

	session, err := c.client.NewSession()
	if err != nil {
		return "", fmt.Errorf("failed to create session: %w", err)
	}
	defer session.Close()

	output, err := session.CombinedOutput(cmd)
	if err != nil {
		c.logger.Error("Command failed: %s\nOutput: %s", cmd, string(output))
		return string(output), fmt.Errorf("command execution failed: %w", err)
	}

	return string(output), nil
}

// ExecuteWithInput runs a command on the remote server, piping stdinContent to its stdin.
func (c *Client) ExecuteWithInput(cmd, stdinContent string) (string, error) {
	c.logger.Debug("Executing command with stdin: %s", cmd)

	session, err := c.client.NewSession()
	if err != nil {
		return "", fmt.Errorf("failed to create session: %w", err)
	}
	defer session.Close()

	session.Stdin = bytes.NewBufferString(stdinContent)
	output, err := session.CombinedOutput(cmd)
	if err != nil {
		c.logger.Error("Command failed: %s\nOutput: %s", cmd, string(output))
		return string(output), fmt.Errorf("command execution failed: %w", err)
	}

	return string(output), nil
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
	var stdout, stderr bytes.Buffer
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
	output := stdout.String() + stderr.String()
	if err != nil {
		return output, fmt.Errorf("remote command: %w", err)
	}
	select {
	case err := <-sent:
		if err != nil {
			return output, fmt.Errorf("stream archive: %w", err)
		}
		return output, nil
	default:
		return output, fmt.Errorf("remote command exited before archive was sent: %w", io.ErrUnexpectedEOF)
	}
}
