// This file implements bounded, exact-byte input reading. It enforces a
// size ceiling and nothing else: whether the bytes are one well-formed
// OSIRIS JSON document is decided by the OSIRIS JSON SDK.

package document

import (
	"errors"
	"fmt"
	"io"
)

// DefaultMaxInputBytes is the input size ceiling applied when a caller
// passes a non-positive limit to Read. It is sized for documents of
// several hundred MiB while still bounding memory for an untrusted
// stream: the read path holds the input several times at peak (raw
// bytes, the retained immutable copy, and the parsed read-only view).
const DefaultMaxInputBytes int64 = 400 << 20 // 400 MiB

// ErrOversizeInput means the input exceeded the configured size bound.
// The CLI adapter maps it to exit code 2.
var ErrOversizeInput = errors.New("document: input exceeds the configured size limit")

// Read consumes r and returns its exact bytes, unmodified, so their
// SHA-256 equals the digest of the source file.
//
// maxBytes caps how much input is read; a value of zero or less selects
// DefaultMaxInputBytes. Larger input fails with ErrOversizeInput.
func Read(r io.Reader, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxInputBytes
	}

	// Read one byte past the limit so an input exactly at the ceiling
	// is accepted while anything larger is caught.
	buf, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("document: reading input: %w", err)
	}
	if int64(len(buf)) > maxBytes {
		return nil, fmt.Errorf("%w (%d bytes)", ErrOversizeInput, maxBytes)
	}
	return buf, nil
}
