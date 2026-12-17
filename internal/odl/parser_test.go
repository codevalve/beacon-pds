package odl

import (
	"strings"
	"testing"
)

const samplePioneerLabel = `PDS_VERSION_ID = PDS3
/* Sample Pioneer 10 Magnetometer Hourly Average Label */
RECORD_TYPE                     = FIXED_LENGTH
RECORD_BYTES                    = 52
FILE_RECORDS                    = 100
^TABLE                          = "P10_MAG_1HR.TAB"

OBJECT                          = TABLE
  INTERCHANGE_FORMAT            = ASCII
  ROWS                          = 100
  COLUMNS                       = 3
  ROW_BYTES                     = 52

  OBJECT                        = COLUMN
    COLUMN_NUMBER               = 1
    NAME                        = "TIMESTAMP"
    DATA_TYPE                   = TIME
    START_BYTE                  = 1
    BYTES                       = 20
    DESCRIPTION                 = "Spacecraft event time
                                   in UTC ISO-8601 format."
  END_OBJECT                    = COLUMN

  OBJECT                        = COLUMN
    COLUMN_NUMBER               = 2
    NAME                        = "B_R"
    DATA_TYPE                   = ASCII_REAL
    START_BYTE                  = 22
    BYTES                       = 10
    UNIT                        = "NANOTESLA"
    MISSING_CONSTANT            = -9999.99
    DESCRIPTION                 = "Radial magnetic field component."
  END_OBJECT                    = COLUMN

  OBJECT                        = COLUMN
    COLUMN_NUMBER               = 3
    NAME                        = "B_MAG"
    DATA_TYPE                   = ASCII_REAL
    START_BYTE                  = 33
    BYTES                       = 10
    UNIT                        = "NANOTESLA"
    MISSING_CONSTANT            = 999.99
  END_OBJECT                    = COLUMN
END_OBJECT                      = TABLE
END
`

func TestParseValidLabel(t *testing.T) {
	lbl, err := Parse(strings.NewReader(samplePioneerLabel))
	if err != nil {
		t.Fatalf("Parse() unexpected error: %v", err)
	}

	if lbl.RecordBytes != 52 {
		t.Errorf("RecordBytes = %d, want 52", lbl.RecordBytes)
	}
	if lbl.Rows != 100 {
		t.Errorf("Rows = %d, want 100", lbl.Rows)
	}
	if lbl.TableFile != "P10_MAG_1HR.TAB" {
		t.Errorf("TableFile = %q, want %q", lbl.TableFile, "P10_MAG_1HR.TAB")
	}
	if len(lbl.Columns) != 3 {
		t.Fatalf("len(Columns) = %d, want 3", len(lbl.Columns))
	}

	c0 := lbl.Columns[0]
	if c0.Name != "TIMESTAMP" || c0.DataType != "TIME" || c0.StartByte != 1 || c0.Bytes != 20 {
		t.Errorf("unexpected col[0]: %+v", c0)
	}
	if want := "Spacecraft event time in UTC ISO-8601 format."; c0.Description != want {
		t.Errorf("col[0].Description = %q, want %q", c0.Description, want)
	}

	c1 := lbl.Columns[1]
	if c1.Unit != "NANOTESLA" || c1.MissingConstant != "-9999.99" {
		t.Errorf("unexpected col[1] unit/missing: %+v", c1)
	}
}

func TestParseMissingRecordBytes(t *testing.T) {
	input := `PDS_VERSION_ID = PDS3
END
`
	if _, err := Parse(strings.NewReader(input)); err == nil {
		t.Fatal("expected error for missing RECORD_BYTES, got nil")
	}
}

func TestParseUnterminatedColumn(t *testing.T) {
	input := `RECORD_BYTES = 20
OBJECT = COLUMN
  NAME = "BROKEN"
  DATA_TYPE = ASCII_INTEGER
  START_BYTE = 1
  BYTES = 5
END
`
	if _, err := Parse(strings.NewReader(input)); err == nil {
		t.Fatal("expected error for unterminated COLUMN object, got nil")
	}
}

func TestUnquoteSingleAndDouble(t *testing.T) {
	if got := unquote(`'N/A'`); got != "N/A" {
		t.Errorf("unquote single = %q, want N/A", got)
	}
	if got := unquote(`"NANOTESLA"`); got != "NANOTESLA" {
		t.Errorf("unquote double = %q, want NANOTESLA", got)
	}
}

func TestParseRowBytesAndBytesPointer(t *testing.T) {
	input := `PDS_VERSION_ID = PDS3
DATA_SET_ID = {"DS-1",
               "DS-2"}
RECORD_TYPE = STREAM
^TABLE = ("DATA.STS", 18070 <BYTES>)
OBJECT = TABLE
  ROW_BYTES = 111
  OBJECT = COLUMN
    NAME = "VAL"
    DATA_TYPE = ASCII_REAL
    START_BYTE = 1
    BYTES = 10
  END_OBJECT = COLUMN
END_OBJECT = TABLE
END
`
	lbl, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if lbl.RecordBytes != 111 || lbl.TableOffsetBytes != 18069 || lbl.TableStartRecord != 1 {
		t.Fatalf("unexpected label: %+v", lbl)
	}
}
