package docker

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/chenjiexu/cratehop/internal/parser"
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
	reader, err := m.client.ImageSave(ctx, []string{parser.DefaultEmptyTag(imageName)})
	if err != nil {
		return fmt.Errorf("failed to save image %s: %w", imageName, err)
	}
	defer reader.Close()

	var finish func() error
	if compress {
		gz := gzip.NewWriter(writer)
		writer, finish = gz, gz.Close
	} else {
		// Combine tar header and member reads before crossing the SSH pipe.
		buf := bufio.NewWriterSize(writer, 64<<10)
		writer, finish = buf, buf.Flush
	}

	dest := &progressWriter{writer: writer, onProgress: onProgress}
	err = copyImageArchive(dest, reader)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil {
		err = finish()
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
	if pw.onProgress != nil {
		pw.onProgress(pw.written)
	}
	return n, err
}

// copyImageArchive checks tar framing as it streams the original bytes.
// Docker can report an error after HTTP 200, including at the end of a tar.
// Do not assume a particular image layout or unpack members onto disk.
func copyImageArchive(dst *progressWriter, src io.Reader) error {
	stream := io.TeeReader(src, dst)
	tr := tar.NewReader(stream)
	for {
		before := dst.written
		_, err := tr.Next()
		if err == io.EOF {
			// archive/tar also accepts an EOF with zero or one end blocks.
			// Docker's exporter writes two. The previous member can have at
			// most 511 bytes of padding before those blocks.
			if before == 0 || dst.written-before < 1024 {
				return io.ErrUnexpectedEOF
			}
			break
		}
		if err != nil {
			return fmt.Errorf("invalid Docker archive header: %w", err)
		}
		if _, err := io.Copy(io.Discard, tr); err != nil {
			return fmt.Errorf("read Docker archive member: %w", err)
		}
	}
	// Preserve optional zero padding and surface late transport errors.
	if _, err := io.Copy(zeroPadding{}, stream); err != nil {
		return err
	}
	if dst.written%512 != 0 {
		return io.ErrUnexpectedEOF
	}
	return nil
}

type zeroPadding struct{}

func (zeroPadding) Write(p []byte) (int, error) {
	for _, b := range p {
		if b != 0 {
			return 0, fmt.Errorf("unexpected data after Docker archive")
		}
	}
	return len(p), nil
}
