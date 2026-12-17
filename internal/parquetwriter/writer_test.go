package parquetwriter

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/codevalve/beacon-pds/internal/odl"
	"github.com/codevalve/beacon-pds/internal/reader"
	"github.com/parquet-go/parquet-go"
)

func TestWriterRoundTripAndSentinels(t *testing.T) {
	label := &odl.Label{
		RecordBytes: 50,
		Columns: []odl.Column{
			{Name: "TIMESTAMP", DataType: "TIME", StartByte: 1, Bytes: 20},
			{Name: "ORBIT", DataType: "ASCII_INTEGER", StartByte: 22, Bytes: 5, MissingConstant: "-999"},
			{Name: "B_MAG", DataType: "ASCII_REAL", StartByte: 28, Bytes: 10, MissingConstant: "999.99"},
			{Name: "QUALITY", DataType: "CHARACTER", StartByte: 39, Bytes: 4, MissingConstant: "NA"},
		},
	}

	var buf bytes.Buffer
	w, err := New(&buf, label)
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}

	// Row 1: valid values
	if err := w.WriteRow(1, [][]byte{
		[]byte("1973-12-03T10:00:00Z"),
		[]byte("42"),
		[]byte("12.5"),
		[]byte("GOOD"),
	}); err != nil {
		t.Fatalf("WriteRow(1) error: %v", err)
	}

	// Row 2: sentinels (including numeric-equivalent 999.990)
	if err := w.WriteRow(2, [][]byte{
		[]byte("1973-337T11:00:00"),
		[]byte("-999"),
		[]byte("999.990"),
		[]byte("NA"),
	}); err != nil {
		t.Fatalf("WriteRow(2) error: %v", err)
	}

	if err := w.Close(); err != nil {
		t.Fatalf("Close() error: %v", err)
	}

	pf, err := parquet.OpenFile(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("parquet.OpenFile() error: %v", err)
	}
	if pf.NumRows() != 2 {
		t.Fatalf("NumRows = %d, want 2", pf.NumRows())
	}

	pr := parquet.NewReader(pf)
	defer pr.Close()

	tsIdx, _ := w.Schema().Lookup("TIMESTAMP")
	orbIdx, _ := w.Schema().Lookup("ORBIT")
	magIdx, _ := w.Schema().Lookup("B_MAG")
	qIdx, _ := w.Schema().Lookup("QUALITY")

	rows := make([]parquet.Row, 2)
	n, err := pr.ReadRows(rows)
	if err != nil && !errors.Is(err, io.EOF) {
		t.Fatalf("ReadRows() error: %v", err)
	}
	if n != 2 {
		t.Fatalf("ReadRows() = %d, want 2", n)
	}

	r0 := rows[0]
	wantT0 := time.Date(1973, 12, 3, 10, 0, 0, 0, time.UTC).UnixMilli()
	if got := r0[tsIdx.ColumnIndex].Int64(); got != wantT0 {
		t.Errorf("row0 TIMESTAMP = %d, want %d", got, wantT0)
	}
	if got := r0[orbIdx.ColumnIndex].Int64(); got != 42 {
		t.Errorf("row0 ORBIT = %d, want 42", got)
	}
	if got := r0[magIdx.ColumnIndex].Double(); got != 12.5 {
		t.Errorf("row0 B_MAG = %v, want 12.5", got)
	}
	if got := string(r0[qIdx.ColumnIndex].ByteArray()); got != "GOOD" {
		t.Errorf("row0 QUALITY = %q, want GOOD", got)
	}

	r1 := rows[1]
	wantT1 := time.Date(1973, 12, 3, 11, 0, 0, 0, time.UTC).UnixMilli()
	if got := r1[tsIdx.ColumnIndex].Int64(); got != wantT1 {
		t.Errorf("row1 TIMESTAMP = %d, want %d", got, wantT1)
	}
	if !r1[orbIdx.ColumnIndex].IsNull() {
		t.Errorf("row1 ORBIT expected null, got %v", r1[orbIdx.ColumnIndex])
	}
	if !r1[magIdx.ColumnIndex].IsNull() {
		t.Errorf("row1 B_MAG expected null, got %v", r1[magIdx.ColumnIndex])
	}
	if !r1[qIdx.ColumnIndex].IsNull() {
		t.Errorf("row1 QUALITY expected null, got %v", r1[qIdx.ColumnIndex])
	}
}

func TestWriterBadFieldReturnsRowError(t *testing.T) {
	label := &odl.Label{
		RecordBytes: 10,
		Columns: []odl.Column{
			{Name: "B_MAG", DataType: "ASCII_REAL", StartByte: 1, Bytes: 8},
		},
	}

	var buf bytes.Buffer
	w, err := New(&buf, label)
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}

	err = w.WriteRow(5, [][]byte{[]byte("NOT_A_NUM")})
	var re reader.RowError
	if !errors.As(err, &re) {
		t.Fatalf("expected reader.RowError, got %T (%v)", err, err)
	}
	if re.RowNumber != 5 || re.Column != "B_MAG" {
		t.Errorf("unexpected RowError: %+v", re)
	}
}

func TestParsePDSTimestampSecond60Rollover(t *testing.T) {
	t1, err := parsePDSTimestamp("1973-11-25T00:47:60.000")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want1 := time.Date(1973, 11, 25, 0, 48, 0, 0, time.UTC)
	if !t1.Equal(want1) {
		t.Errorf("got %v, want %v", t1, want1)
	}

	t2, err := parsePDSTimestamp("1973-11-30T23:59:60.000")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want2 := time.Date(1973, 12, 1, 0, 0, 0, 0, time.UTC)
	if !t2.Equal(want2) {
		t.Errorf("got %v, want %v", t2, want2)
	}
}
