package parser

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func newTestESEContext() *ESEContext {
	return &ESEContext{
		Profile:  NewESEProfile(),
		PageSize: 4096,
		Version:  0x620,
		Revision: 0x11,
	}
}

func TestParseTwoValueBounds(t *testing.T) {
	pass := func(b []byte) any { return append([]byte(nil), b...) }

	if got := ParseTwoValue(nil, pass); got != nil {
		t.Fatalf("expected nil for empty buffer, got %#v", got)
	}
	if got := ParseTwoValue([]byte{1}, pass); got != nil {
		t.Fatalf("expected nil when 1+lenFstValue exceeds len(buffer), got %#v", got)
	}

	got := ParseTwoValue([]byte{2, 'a', 'b', 'c'}, pass)
	if len(got) != 2 {
		t.Fatalf("expected 2 values, got %d (%#v)", len(got), got)
	}
	if !bytes.Equal(got[0].([]byte), []byte("ab")) || !bytes.Equal(got[1].([]byte), []byte("c")) {
		t.Fatalf("unexpected values: %#v", got)
	}
}

func TestParseMultiValueBounds(t *testing.T) {
	tbl := &Table{LongValueLookup: NewLongValueLookup()}
	pass := func(b []byte) any { return append([]byte(nil), b...) }

	for _, buf := range [][]byte{
		nil,
		{0x04},
		{0x00, 0x00},
		{0x08, 0x00, 0x04, 0x00},
	} {
		if got := tbl.ParseMultiValue(buf, pass, false, false); got != nil {
			t.Fatalf("expected nil for buffer %x, got %#v", buf, got)
		}
	}

	// 2 entries: offsets 4 and 6 in an 8-byte buffer -> "ab", "cd".
	valid := []byte{0x04, 0x00, 0x06, 0x00, 'a', 'b', 'c', 'd'}
	got := tbl.ParseMultiValue(valid, pass, false, false)
	if len(got) != 2 {
		t.Fatalf("expected 2 values, got %d (%#v)", len(got), got)
	}
	if !bytes.Equal(got[0].([]byte), []byte("ab")) || !bytes.Equal(got[1].([]byte), []byte("cd")) {
		t.Fatalf("unexpected values: %#v", got)
	}
}

func TestParseTaggedValuesClampsCorruptOffset(t *testing.T) {
	ctx := newTestESEContext()
	// First tag: id=0x0100, offset=0x1ffc (far past the 4-byte buffer).
	buf := make([]byte, 4)
	binary.LittleEndian.PutUint16(buf[0:2], 0x0100)
	binary.LittleEndian.PutUint16(buf[2:4], 0x1ffc)

	got := ParseTaggedValues(ctx, buf)
	if len(got) != 1 {
		t.Fatalf("expected 1 clamped tag entry, got %d", len(got))
	}
	if len(got[0x0100].data) != 0 {
		t.Fatalf("expected empty data slice for clamped offset, got %x", got[0x0100].data)
	}
}

func TestLongValueBufferNegativeLength(t *testing.T) {
	lv := &LongValue{
		Value: &Value{
			reader:     &BufferReaderAt{buffer: make([]byte, 4)},
			BufferSize: 2,
		},
		Key: Key{end_offset: 8},
	}
	if got := lv.Buffer(); got != nil {
		t.Fatalf("expected nil for negative computed length, got %#v", got)
	}
}

func TestLVKeyBufferCompressedTruncatedKey(t *testing.T) {
	ctx := newTestESEContext()
	pageBuf := make([]byte, 4096)
	// External tag (tag 0 at end of 4KB page): offset=0, size=2.
	extTagOff := 4096 - 4
	binary.LittleEndian.PutUint16(pageBuf[extTagOff:extTagOff+2], 2)
	binary.LittleEndian.PutUint16(pageBuf[extTagOff+2:extTagOff+4], 0)
	ctx.Reader = &BufferReaderAt{buffer: pageBuf}
	header := &PageHeader{
		PageHeader_: ctx.Profile.PageHeader_(ctx.Reader, 0),
	}

	tagBuf := make([]byte, 4)
	binary.LittleEndian.PutUint16(tagBuf[2:4], fNDCompressed)
	tag := ctx.Profile.Tag(&BufferReaderAt{buffer: tagBuf}, 0)

	// Short key buffer claiming PrefixLength=2, SuffixLength=6 while reader only has 5 bytes total.
	lvBuf := make([]byte, 5)
	binary.LittleEndian.PutUint16(lvBuf[ctx.Profile.Off_LVKEY_BUFFER_PrefixLength:], 2)
	binary.LittleEndian.PutUint16(lvBuf[ctx.Profile.Off_LVKEY_BUFFER_SuffixLength:], 6)
	lvKey := ctx.Profile.LVKEY_BUFFER(&BufferReaderAt{buffer: lvBuf}, 0)

	key := lvKey.ParseKey(ctx, header, &Value{Tag: tag})
	if len(key.prefix) != 2 || len(key.suffix) != 6 {
		t.Fatalf("unexpected key lengths: prefix=%d suffix=%d", len(key.prefix), len(key.suffix))
	}
}

func TestValueGetBufferNonPositiveSize(t *testing.T) {
	for _, size := range []int64{0, -4} {
		v := &Value{reader: &BufferReaderAt{}, BufferSize: size}
		if got := v.GetBuffer(); got != nil {
			t.Fatalf("expected nil for BufferSize=%d, got %#v", size, got)
		}
	}
}

func TestWinFileTime64BinShortSlice(t *testing.T) {
	if got := WinFileTime64Bin([]byte{1, 2, 3}); !got.IsZero() {
		t.Fatalf("expected zero time for short slice, got %v", got)
	}
}

func TestTagToRecordShortTaggedPrimitives(t *testing.T) {
	ctx := newTestESEContext()
	// Build a minimal leaf record with a single empty tagged value (id=0x0100, offset=4).
	rec := make([]byte, 2+4+4)
	// ESENT_LEAF_ENTRY: LocalPageKeySize = 0
	// ESENT_DATA_DEFINITION_HEADER @ offset 2: LastFixedType=0, LastVariableDataType=127, VariableSizeOffset=4
	rec[2] = 0
	rec[3] = 127
	binary.LittleEndian.PutUint16(rec[4:6], 4)
	// RecordTag @ offset 6: Identifier=0x0100, TagData=4 (0-byte payload)
	binary.LittleEndian.PutUint16(rec[6:8], 0x0100)
	binary.LittleEndian.PutUint16(rec[8:10], 4)

	val := &Value{
		Tag:          ctx.Profile.Tag(&BufferReaderAt{buffer: make([]byte, 4)}, 0),
		reader:       &BufferReaderAt{buffer: rec},
		BufferOffset: 0,
		BufferSize:   int64(len(rec)),
	}
	header := &PageHeader{PageHeader_: ctx.Profile.PageHeader_(ctx.Reader, 0)}

	cases := []struct {
		colType    string
		spaceUsage int64
	}{
		{"Boolean", 1},
		{"Signed byte", 1},
		{"Signed short", 2},
		{"Unsigned short", 2},
		{"Signed long", 4},
		{"Unsigned long", 4},
		{"Single precision FP", 4},
		{"Double precision FP", 8},
		{"DateTime", 8},
		{"Long long", 8},
		{"Currency", 8},
	}

	for _, tc := range cases {
		t.Run(tc.colType, func(t *testing.T) {
			tbl := &Table{
				ctx: ctx,
				Columns: []*ColumnSpec{{
					Name:       "c",
					Identifier: 0x0100,
					Type:       tc.colType,
					SpaceUsage: tc.spaceUsage,
				}},
				LongValueLookup: NewLongValueLookup(),
			}
			row := tbl.tagToRecord(val, header)
			if v, ok := row.Get("c"); !ok || v != nil {
				t.Fatalf("expected nil value for truncated %s, got ok=%v v=%#v", tc.colType, ok, v)
			}
		})
	}
}

func TestCatalogLongValueWithoutTable(t *testing.T) {
	ctx := newTestESEContext()
	rec := make([]byte, 64)
	// ESENT_DATA_DEFINITION_HEADER @ offset 2: LastVariableDataType=128, VariableSizeOffset=40
	rec[3] = 128
	binary.LittleEndian.PutUint16(rec[4:6], 40)
	// ESENT_CATALOG_DATA_DEFINITION_ENTRY starts @ offset 6: Type=4 (CATALOG_TYPE_LONG_VALUE)
	binary.LittleEndian.PutUint16(rec[6+ctx.Profile.Off_ESENT_CATALOG_DATA_DEFINITION_ENTRY_Type:], 4)

	val := &Value{
		Tag:          ctx.Profile.Tag(&BufferReaderAt{buffer: make([]byte, 4)}, 0),
		reader:       &BufferReaderAt{buffer: rec},
		BufferOffset: 0,
		BufferSize:   int64(len(rec)),
	}
	cat := &Catalog{ctx: ctx}
	if err := cat.__addItem(nil, 0, val); err == nil {
		t.Fatal("expected error when adding CATALOG_TYPE_LONG_VALUE without current table")
	}
}
