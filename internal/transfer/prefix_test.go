package transfer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"testing"
)

type countedArchive struct {
	io.ReaderAt
	bytes int64
}

func (r *countedArchive) ReadAt(p []byte, off int64) (int, error) {
	n, err := r.ReaderAt.ReadAt(p, off)
	r.bytes += int64(n)
	return n, err
}

func TestResumePrefixReadsOnlyRemainingBytes(t *testing.T) {
	data := bytes.Repeat([]byte("abcdefghijklm"), 217)
	p := prefixIndex{h: sha256.New(), step: 64}
	for off := 0; off < len(data); off += 151 {
		chunk := data[off:min(off+151, len(data))]
		if n, err := p.Write(chunk); err != nil || n != len(chunk) {
			t.Fatal(n, err)
		}
	}
	if fmt.Sprintf("%x", p.h.Sum(nil)) != fmt.Sprintf("%x", sha256.Sum256(data)) {
		t.Fatal("export digest changed")
	}
	for _, size := range []int64{0, 1, 63, 64, 129, 2027, 167, 2819, 128} {
		r := countedArchive{ReaderAt: bytes.NewReader(data)}
		got, err := p.digest(t.Context(), &r, size)
		if err != nil || got != fmt.Sprintf("%x", sha256.Sum256(data[:size])) || r.bytes != size%p.step {
			t.Fatalf("prefix=%d reread=%d digest=%s error=%v", size, r.bytes, got, err)
		}
	}
}

func TestResumePrefixFallbackAndCancellation(t *testing.T) {
	data := bytes.Repeat([]byte("fixture"), 100)
	p := prefixIndex{h: sha256.New(), step: 64}
	_, _ = p.Write(data)
	p.states[1] = []byte("unavailable")
	for _, idx := range []*prefixIndex{{}, &p} {
		r := countedArchive{ReaderAt: bytes.NewReader(data)}
		got, err := idx.digest(t.Context(), &r, 140)
		if err != nil || got != fmt.Sprintf("%x", sha256.Sum256(data[:140])) || r.bytes != 140 {
			t.Fatal(got, err, r.bytes)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := idx.digest(ctx, &r, 64); !errors.Is(err, context.Canceled) {
			t.Fatal("ignored cancellation", err)
		}
		if _, err := idx.digest(t.Context(), bytes.NewReader(data[:649]), 670); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatal("ignored truncation", err)
		}
	}
}

func TestResumePrefixMemoryBound(t *testing.T) {
	data := bytes.Repeat([]byte("chunk-contents"), 64*maxPrefixStates)
	p := prefixIndex{h: sha256.New(), step: 64}
	if n, err := p.Write(data); err != nil || n != len(data) {
		t.Fatal(n, err)
	}
	if len(p.states) > maxPrefixStates || p.step <= 64 {
		t.Fatal(len(p.states), p.step)
	}
	for _, size := range []int64{127, 64*maxPrefixStates + 57, int64(len(data)) - 3} {
		r := countedArchive{ReaderAt: bytes.NewReader(data)}
		got, err := p.digest(t.Context(), &r, size)
		if err != nil || got != fmt.Sprintf("%x", sha256.Sum256(data[:size])) || r.bytes != size%p.step {
			t.Fatal(size, err, r.bytes)
		}
	}
}
