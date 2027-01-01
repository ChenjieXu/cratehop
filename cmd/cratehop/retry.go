package main

import (
	"errors"
	"os"
	"strings"

	"github.com/chenjiexu/cratehop/internal/models"
	"github.com/chenjiexu/cratehop/internal/parser"
)

// A line is active until the transfer acknowledges completion or a skip.
// Replace only the leading space with '#': even an interrupted process leaves
// a normal manifest in the original order, with unconfirmed images active.
type retryManifest struct {
	file    *os.File
	offsets map[string]int64
	err     error
}

var errRetrySize = errors.New("normalized retry manifest exceeds 1 MiB")

func createRetryManifest(path string, images []models.ImageInfo) (*retryManifest, error) {
	offsets := make(map[string]int64, len(images))
	var lines strings.Builder
	for _, img := range images {
		name := img.FullName()
		offsets[name] = int64(lines.Len())
		lines.WriteByte(' ')
		lines.WriteString(name)
		lines.WriteByte('\n')
		if lines.Len() > parser.MaxManifestBytes {
			return nil, errRetrySize
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	if _, err = f.WriteString(lines.String()); err == nil {
		err = f.Sync()
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return &retryManifest{file: f, offsets: offsets}, nil
}

// The reporter mutex serializes acknowledgements and shutdown, including
// late callbacks from a worker when cancellation has timed out.
func (m *retryManifest) acknowledge(name string) {
	if pos, ok := m.offsets[name]; ok {
		if _, err := m.file.WriteAt([]byte{'#'}, pos); err != nil {
			m.err = err
			return
		}
		delete(m.offsets, name)
	}
}

func (r *reporter) closeRetry() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	m := r.retry
	r.retry = nil
	return errors.Join(m.err, m.file.Sync(), m.file.Close())
}
