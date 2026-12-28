package parser

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestTagFFlagsExtractsTopThreeBits(t *testing.T) {
	profile := NewESEProfile()
	cases := []struct {
		raw  uint16
		want uint16
	}{
		{0x0000, 0},
		{0x1fff, 0},
		{0x2008, 1},
		{0x8008, 4},
		{0xe000, 7},
	}
	for _, tc := range cases {
		buf := make([]byte, 4)
		binary.LittleEndian.PutUint16(buf[2:4], tc.raw)
		tag := profile.Tag(bytes.NewReader(buf), 0)
		if got := tag.FFlags(); got != tc.want {
			t.Fatalf("_ValueOffset=%#04x: FFlags()=%d, want %d", tc.raw, got, tc.want)
		}
	}
}
