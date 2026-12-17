package reader

import (
	"strings"
	"testing"

	"github.com/codevalve/beacon-pds/internal/odl"
)

func TestStreamValidAndRejectedRows(t *testing.T) {
	label := &odl.Label{
		RecordBytes: 20, // 18 chars + "\r\n"
		Columns: []odl.Column{
			{Name: "ID", DataType: "ASCII_INTEGER", StartByte: 1, Bytes: 4},
			{Name: "VAL", DataType: "ASCII_REAL", StartByte: 6, Bytes: 7},
			{Name: "FLAG", DataType: "CHARACTER", StartByte: 14, Bytes: 5},
		},
	}

	// Row 1: exact 20 bytes
	// Row 2: short row (10 bytes) -> rejected
	// Row 3: exact 20 bytes
	input := "   1   12.34 OK   \r\n" +
		"bad_short\n" +
		"   2 -999.99 ERR  \r\n"

	var rows [][]string
	var rejects []RowError

	stats, err := Stream(strings.NewReader(input), label, Options{
		OnReject: func(re RowError) error {
			rejects = append(rejects, re)
			return nil
		},
	}, func(_ int, fields [][]byte) error {
		row := make([]string, len(fields))
		for i, f := range fields {
			row[i] = string(f)
		}
		rows = append(rows, row)
		return nil
	})
	if err != nil {
		t.Fatalf("Stream() unexpected error: %v", err)
	}

	if stats.TotalRows != 3 || stats.AcceptedRows != 2 || stats.RejectedRows != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	if len(rejects) != 1 || rejects[0].RowNumber != 2 {
		t.Fatalf("unexpected rejects: %+v", rejects)
	}
	if rows[0][0] != "1" || rows[0][1] != "12.34" || rows[0][2] != "OK" {
		t.Errorf("unexpected row 0: %v", rows[0])
	}
	if rows[1][0] != "2" || rows[1][1] != "-999.99" || rows[1][2] != "ERR" {
		t.Errorf("unexpected row 1: %v", rows[1])
	}
}

func TestStreamStrictFailsLoudly(t *testing.T) {
	label := &odl.Label{
		RecordBytes: 10,
		Columns: []odl.Column{
			{Name: "A", DataType: "CHARACTER", StartByte: 1, Bytes: 8},
		},
	}

	_, err := Stream(strings.NewReader("short\n"), label, Options{}, func(_ int, _ [][]byte) error {
		return nil
	})
	if err == nil {
		t.Fatal("expected error for mismatched RECORD_BYTES in strict mode, got nil")
	}
}

func TestStreamDelimitedCSV(t *testing.T) {
	label := &odl.Label{
		Delimiter:        ",",
		TableOffsetBytes: 12, // skip "TIME,B_MAG\r\n" header
		Columns: []odl.Column{
			{Number: 1, Name: "TIME", DataType: "TIME"},
			{Number: 2, Name: "B_MAG", DataType: "ASCII_REAL"},
		},
	}

	input := "TIME,B_MAG\r\n2020-01-01T00:00:00Z, 4.25\r\n2020-01-01T00:01:00Z, 5.50\r\n"
	var got [][]string
	stats, err := Stream(strings.NewReader(input), label, Options{}, func(_ int, fields [][]byte) error {
		got = append(got, []string{string(fields[0]), string(fields[1])})
		return nil
	})
	if err != nil {
		t.Fatalf("Stream() delimited error: %v", err)
	}
	if stats.AcceptedRows != 2 || stats.RejectedRows != 0 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	if got[0][0] != "2020-01-01T00:00:00Z" || got[0][1] != "4.25" {
		t.Errorf("unexpected row 0: %v", got[0])
	}
}
