package transfer

import (
	"context"
	"crypto/sha256"
	"encoding"
	"fmt"
	"hash"
	"io"
)

const maxPrefixStates = 2048

// prefixIndex hashes the export once. Its job-local checkpoints never cross
// a process boundary. Reconnecting still requires a matching remote prefix
// and the receiver still verifies the entire archive before publishing it.
type prefixIndex struct {
	h             hash.Hash
	step, written int64
	states        [][]byte
}

func (p *prefixIndex) Write(data []byte) (int, error) {
	snapshot, ok := p.h.(encoding.BinaryMarshaler)
	if !ok {
		return p.h.Write(data)
	}
	size := len(data)
	for len(data) > 0 {
		n := min(int64(len(data)), p.step-p.written%p.step)
		p.h.Write(data[:n]) // hash.Hash.Write always consumes its input.
		data = data[n:]
		p.written += n
		if p.written%p.step != 0 {
			continue
		}
		state, err := snapshot.MarshalBinary()
		if err != nil {
			state = nil // Fall back to a full read at this boundary.
		}
		p.states = append(p.states, state)
		if len(p.states) == maxPrefixStates {
			// Keep the same memory bound even for archives larger than 128 GiB.
			half := maxPrefixStates / 2
			for i := range half {
				p.states[i] = p.states[2*i+1]
			}
			clear(p.states[half:])
			p.states = p.states[:half]
			p.step *= 2
		}
	}
	return size, nil
}

func (p *prefixIndex) digest(ctx context.Context, src io.ReaderAt, size int64) (string, error) {
	h := sha256.New()
	var start int64
	if p.step > 0 {
		index := size / p.step
		if restore, ok := h.(encoding.BinaryUnmarshaler); ok && index > 0 && index <= int64(len(p.states)) {
			if err := restore.UnmarshalBinary(p.states[index-1]); err == nil {
				start = index * p.step
			} else {
				h.Reset()
			}
		}
	}
	chunk := io.NewSectionReader(src, start, size-start)
	buf := make([]byte, 256<<10)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := chunk.Read(buf)
		h.Write(buf[:n])
		start += int64(n)
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	if start != size {
		return "", io.ErrUnexpectedEOF
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
