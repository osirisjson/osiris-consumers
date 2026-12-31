// Tests for bounded exact-byte input reading: bytes are returned
// unmodified and the size ceiling is enforced.

package document

import (
	"errors"
	"strings"
	"testing"
)

func TestReadReturnsExactBytes(t *testing.T) {
	// Surrounding whitespace is kept, and content is not inspected:
	// well-formedness is the OSIRIS JSON SDK's decision.
	for _, in := range []string{"  {\"version\":\"1.0.0\"}\n\t ", `{"a":1}{"b":2}`, ""} {
		got, err := Read(strings.NewReader(in), 0)
		if err != nil {
			t.Fatalf("Read(%q): %v", in, err)
		}
		if string(got) != in {
			t.Errorf("Read returned %q, want %q", got, in)
		}
	}
}

func TestReadEnforcesSizeBound(t *testing.T) {
	_, err := Read(strings.NewReader(strings.Repeat("0", 33)), 32)
	if !errors.Is(err, ErrOversizeInput) {
		t.Fatalf("Read error = %v, want ErrOversizeInput", err)
	}
}

func TestReadAcceptsInputExactlyAtBound(t *testing.T) {
	in := `{"k":"v"}`
	got, err := Read(strings.NewReader(in), int64(len(in)))
	if err != nil {
		t.Fatalf("Read at exact bound: %v", err)
	}
	if string(got) != in {
		t.Fatalf("Read returned %q, want %q", got, in)
	}
}
