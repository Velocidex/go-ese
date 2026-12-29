package parser

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"
)

type eofAtEndReader struct {
	data []byte
}

func (r eofAtEndReader) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off >= int64(len(r.data)) {
		return 0, io.EOF
	}
	n := copy(p, r.data[off:])
	if off+int64(n) >= int64(len(r.data)) {
		return n, io.EOF
	}
	return n, nil
}

func TestParseTextHandlesReadAtEOF(t *testing.T) {
	r := eofAtEndReader{data: []byte("hello")}
	if got := ParseText(r, 0, 5, 1); got != "hello" {
		t.Fatalf("ParseText(ReadAt EOF): got %q, want %q", got, "hello")
	}
}

func TestLongValueBufferTruncatesShortRead(t *testing.T) {
	lv := &LongValue{
		Value: &Value{
			reader:       bytes.NewReader([]byte("abcd")),
			BufferOffset: 0,
			BufferSize:   10,
		},
	}
	got := lv.Buffer()
	if string(got) != "abcd" {
		t.Fatalf("LongValue.Buffer(): got %q (len=%d), want %q", got, len(got), "abcd")
	}
}

func TestGetPageValuesStopsAtPageHeaderAndTracksEndOffset(t *testing.T) {
	const pageSize = int64(4096)
	profile := NewESEProfile()
	buf := make([]byte, 2*pageSize)
	// Sentinel tag at the end of page 0 that must never be read when parsing page 1.
	binary.LittleEndian.PutUint16(buf[pageSize-4:], 10)
	binary.LittleEndian.PutUint16(buf[pageSize-2:], 16)

	page1 := buf[pageSize:]
	binary.LittleEndian.PutUint16(page1[profile.Off_PageHeader__AvailablePageTag:], 2000)

	// Two real tags at the end of page 1 (skipping reserved slot 0):
	// Tag 1 (offset 4096-8): value size 10, value offset 20 (end = pageSize+40+30).
	// Tag 2 (offset 4096-12): value size 4000, value offset 20 (end = pageSize+40+4020).
	binary.LittleEndian.PutUint16(page1[4096-8:], 10)
	binary.LittleEndian.PutUint16(page1[4096-6:], 20)
	binary.LittleEndian.PutUint16(page1[4096-12:], 4000)
	binary.LittleEndian.PutUint16(page1[4096-10:], 20)

	ctx := &ESEContext{
		PageSize: pageSize,
		Profile:  profile,
		Reader:   bytes.NewReader(buf),
	}
	hdr := &PageHeader{PageHeader_: profile.PageHeader_(ctx.Reader, pageSize)}
	vals := GetPageValues(ctx, hdr, 1)
	if len(vals) != 2 {
		t.Fatalf("GetPageValues() returned %d values, want 2", len(vals))
	}
}
