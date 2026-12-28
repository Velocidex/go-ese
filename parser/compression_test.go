package parser

import (
	"bytes"
	"testing"
)

func TestDecompress7BitCompressionDoesNotMutateBackingArray(t *testing.T) {
	// Sub-slice with spare capacity: append(buf[i:i+1], 0) at the last byte
	// overwrites backing[len(buf)] if the backing array is reused directly.
	backing := []byte{0x09, 0x41, 0x62, 0x99}
	input := backing[:3]
	wantBacking := append([]byte(nil), backing...)

	got1 := Decompress7BitCompression(input)
	if !bytes.Equal(backing, wantBacking) {
		t.Fatalf("backing array mutated: got %x, want %x", backing, wantBacking)
	}

	// Ensure identical output against a tightly capped slice.
	tight := append([]byte(nil), input...)
	got2 := Decompress7BitCompression(tight)
	if !bytes.Equal(got1, got2) {
		t.Fatalf("output mismatch: got %x, want %x", got1, got2)
	}
}
