package docker

import (
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// SaveImage exports a Docker image to a file. If compress is true, the output is gzip-compressed.
// onProgress is called periodically with the number of bytes written.
func (m *Manager) SaveImage(imageName string, outputPath string, compress bool, onProgress func(written int64)) error {
	return m.SaveImageContext(context.Background(), imageName, outputPath, compress, onProgress)
}

// SaveImageContext stages the archive beside its destination so failed exports
// cannot truncate an earlier backup.
func (m *Manager) SaveImageContext(ctx context.Context, imageName, outputPath string, compress bool, onProgress func(written int64)) error {
	m.logger.Info("Saving image %s to %s (compress=%v)", imageName, outputPath, compress)

	outFile, err := os.CreateTemp(filepath.Dir(outputPath), ".cratehop-*")
	if err != nil {
		return fmt.Errorf("failed to create output file %s: %w", outputPath, err)
	}
	defer os.Remove(outFile.Name())

	err = m.writeImage(ctx, imageName, outFile, compress, onProgress)
	if closeErr := outFile.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("failed to write image data: %w", err)
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(outFile.Name(), outputPath); err != nil {
		return fmt.Errorf("failed to publish archive: %w", err)
	}
	m.logger.Info("Image saved successfully: %s", outputPath)
	return nil
}

// WriteImageContext exports an image directly to a caller-owned writer.
func (m *Manager) WriteImageContext(ctx context.Context, imageName string, dst io.Writer, compress bool) error {
	return m.writeImage(ctx, imageName, dst, compress, nil)
}

func (m *Manager) writeImage(ctx context.Context, imageName string, writer io.Writer, compress bool, onProgress func(int64)) error {
	reader, err := m.client.ImageSave(ctx, []string{imageName})
	if err != nil {
		return fmt.Errorf("failed to save image %s: %w", imageName, err)
	}
	defer reader.Close()

	var gzWriter *gzip.Writer
	if compress {
		gzWriter = gzip.NewWriter(writer)
		writer = gzWriter
	}

	// Wrap with progress tracking if callback provided
	if onProgress != nil {
		writer = &progressWriter{
			writer:     writer,
			onProgress: onProgress,
		}
	}

	n, err := io.Copy(writer, reader)
	if err == nil && n == 0 {
		return io.ErrUnexpectedEOF
	}
	if gzWriter != nil && err == nil {
		err = gzWriter.Close()
	}
	if err != nil {
		return err
	}
	return ctx.Err()
}

// progressWriter wraps an io.Writer to track bytes written.
type progressWriter struct {
	writer     io.Writer
	written    int64
	onProgress func(written int64)
}

func (pw *progressWriter) Write(p []byte) (int, error) {
	n, err := pw.writer.Write(p)
	pw.written += int64(n)
	pw.onProgress(pw.written)
	return n, err
}
