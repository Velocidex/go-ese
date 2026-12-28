package parser

import (
	"encoding/binary"
	"testing"
)

func TestTagToRecordSkipsNonMonotonicVariableLength(t *testing.T) {
	// Leaf entry: LocalPageKeySize = 0 (bytes 0..1)
	// Data definition header at offset 2 (bytes 2..5):
	//   LastFixedType = 0, LastVariableDataType = 129 (cols 128, 129), VariableSizeOffset = 4
	// Variable offset table at offset 6 (bytes 6..9):
	//   col 128: itemLen = 8 (valid binary slice of length 8)
	//   col 129: itemLen = 4 (< prevItemLen 8, previously panicked in ParseString via make([]byte, -4))
	buf := make([]byte, 32)
	buf[2] = 0   // LastFixedType
	buf[3] = 129 // LastVariableDataType
	binary.LittleEndian.PutUint16(buf[4:6], 4)
	binary.LittleEndian.PutUint16(buf[6:8], 8)
	binary.LittleEndian.PutUint16(buf[8:10], 4)
	copy(buf[10:18], []byte{0xde, 0xad, 0xbe, 0xef, 0x01, 0x02, 0x03, 0x04})

	val := &Value{
		reader:       &BufferReaderAt{buf},
		BufferOffset: 0,
		BufferSize:   int64(len(buf)),
	}
	tbl := &Table{
		ctx: newTestESEContext(),
		Columns: []*ColumnSpec{
			{Name: "col1", Identifier: 128, Type: "Binary"},
			{Name: "col2", Identifier: 129, Type: "Binary"},
		},
	}

	row := tbl.tagToRecord(val, nil)
	v1, ok := row.Get("col1")
	if !ok || v1 != "deadbeef01020304" {
		t.Fatalf("unexpected col1: ok=%v val=%#v", ok, v1)
	}
	v2, ok := row.Get("col2")
	if !ok || v2 != nil {
		t.Fatalf("expected col2 to be nil on non-monotonic offset, got ok=%v val=%#v", ok, v2)
	}
}
