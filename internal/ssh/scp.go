package sshclient

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// readAck limits diagnostics to a single buffer even for a malformed peer.
func readAck(r *bufio.Reader, stage string) error {
	code, err := r.ReadByte()
	if err != nil {
		return fmt.Errorf("scp %s: %w", stage, err)
	}
	switch code {
	case 0:
		return nil
	case 1, 2:
		line, _ := r.ReadSlice('\n')
		return fmt.Errorf("scp %s (code %d): %s", stage, code, strings.TrimSpace(string(line)))
	default:
		return fmt.Errorf("scp %s: unexpected response %d", stage, code)
	}
}

// UploadFile transfers a local file to the remote server using the SCP protocol.
func (c *Client) UploadFile(localPath, remotePath string, onProgress func(transferred, total int64)) error {
	c.logger.Info("Uploading file %s to %s", localPath, remotePath)

	f, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("failed to open local file: %w", err)
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		return fmt.Errorf("failed to stat local file: %w", err)
	}
	fileSize := stat.Size()
	fileName := filepath.Base(localPath)

	if !stat.Mode().IsRegular() || remotePath == "" || strings.ContainsAny(fileName, "\r\n") || strings.ContainsAny(remotePath, "\x00\r\n") {
		return fmt.Errorf("invalid SCP file or destination")
	}

	session, err := c.client.NewSession()
	if err != nil {
		return fmt.Errorf("failed to create session: %w", err)
	}
	defer session.Close()

	stdin, err := session.StdinPipe()
	if err != nil {
		return fmt.Errorf("failed to get stdin pipe: %w", err)
	}

	stdout, err := session.StdoutPipe()
	if err != nil {
		return fmt.Errorf("failed to get stdout pipe: %w", err)
	}

	if err := session.Start("scp -t -- " + ShellQuote(remotePath)); err != nil {
		return fmt.Errorf("failed to start scp command: %w", err)
	}
	replies := bufio.NewReader(stdout)
	if err := readAck(replies, "handshake"); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(stdin, "C0600 %d %s\n", fileSize, fileName); err != nil {
		return fmt.Errorf("failed to send file header: %w", err)
	}
	if err := readAck(replies, "header"); err != nil {
		return err
	}

	// Send exactly the announced length. Shrinking files must fail before
	// the receiver mistakes the end marker for another byte of payload.
	buf := make([]byte, 256*1024)
	last := time.Now()
	for sent := int64(0); sent < fileSize; {
		chunk := buf[:min(int64(len(buf)), fileSize-sent)]
		if _, err := io.ReadFull(f, chunk); err != nil {
			return fmt.Errorf("failed to read archive: %w", err)
		}
		n, err := stdin.Write(chunk)
		if err != nil {
			return fmt.Errorf("failed to send file data: %w", err)
		}
		if n != len(chunk) {
			return io.ErrShortWrite
		}
		sent += int64(n)
		if onProgress != nil && sent < fileSize && time.Since(last) >= 100*time.Millisecond {
			onProgress(sent, fileSize)
			last = time.Now()
		}
	}
	if _, err := stdin.Write([]byte{0}); err != nil {
		return fmt.Errorf("failed to send completion signal: %w", err)
	}
	if err := readAck(replies, "completion"); err != nil {
		return err
	}
	if err := stdin.Close(); err != nil {
		return fmt.Errorf("failed to close SCP input: %w", err)
	}

	if err := session.Wait(); err != nil {
		return fmt.Errorf("scp session failed: %w", err)
	}

	if onProgress != nil {
		onProgress(fileSize, fileSize)
	}
	c.logger.Info("File upload complete: %s -> %s (%d bytes)", localPath, remotePath, fileSize)
	return nil
}
