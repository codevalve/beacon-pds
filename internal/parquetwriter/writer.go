package parquetwriter

import (
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/codevalve/beacon-pds/internal/odl"
	"github.com/codevalve/beacon-pds/internal/reader"
	"github.com/parquet-go/parquet-go"
	"github.com/parquet-go/parquet-go/compress"
	"github.com/parquet-go/parquet-go/compress/zstd"
	"github.com/parquet-go/parquet-go/encoding"
)

type colBinding struct {
	col         odl.Column
	schemaIndex int
	hasMissing  bool
	missingInt  int64
	hasMissInt  bool
	missingFlt  float64
	hasMissFlt  bool
}

// Writer streams validated PDS3 rows into an Apache Parquet file.
type Writer struct {
	schema   *parquet.Schema
	pw       *parquet.Writer
	rb       *parquet.RowBuilder
	bindings []colBinding
	batch    []parquet.Row
}

// BuildSchema constructs a dynamic parquet.Schema from a parsed PDS3 Label,
// preserving the column order defined in the label.
func BuildSchema(label *odl.Label) (*parquet.Schema, error) {
	if label == nil || len(label.Columns) == 0 {
		return nil, fmt.Errorf("label has no columns")
	}

	seen := make(map[string]struct{}, len(label.Columns))
	fields := make([]parquet.Field, 0, len(label.Columns))
	for _, col := range label.Columns {
		if _, exists := seen[col.Name]; exists {
			return nil, fmt.Errorf("duplicate column name %q", col.Name)
		}
		seen[col.Name] = struct{}{}
		node, err := nodeForType(col.DataType)
		if err != nil {
			return nil, fmt.Errorf("column %q: %w", col.Name, err)
		}
		fields = append(fields, orderedField{
			Node: parquet.Optional(node),
			name: col.Name,
		})
	}

	return parquet.NewSchema("pds3_table", orderedGroup{fields: fields}), nil
}

type orderedGroup struct {
	fields []parquet.Field
}

func (g orderedGroup) ID() int                      { return 0 }
func (g orderedGroup) String() string               { return "pds3_table" }
func (g orderedGroup) Type() parquet.Type           { return parquet.Group{}.Type() }
func (g orderedGroup) Optional() bool               { return false }
func (g orderedGroup) Repeated() bool               { return false }
func (g orderedGroup) Required() bool               { return true }
func (g orderedGroup) Leaf() bool                   { return false }
func (g orderedGroup) Fields() []parquet.Field      { return g.fields }
func (g orderedGroup) Encoding() encoding.Encoding  { return nil }
func (g orderedGroup) Compression() compress.Codec  { return nil }
func (g orderedGroup) GoType() reflect.Type         { return reflect.TypeOf(struct{}{}) }

type orderedField struct {
	parquet.Node
	name string
}

func (f orderedField) Name() string { return f.name }
func (f orderedField) Value(base reflect.Value) reflect.Value {
	return reflect.Value{}
}

// ParquetTypeName returns the human-readable Parquet type for a PDS3 DATA_TYPE.
func ParquetTypeName(pdsType string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(pdsType)) {
	case "ASCII_INTEGER":
		return "INT64", nil
	case "ASCII_REAL":
		return "DOUBLE", nil
	case "CHARACTER":
		return "UTF8", nil
	case "TIME", "DATE":
		return "TIMESTAMP_MILLIS (UTC)", nil
	default:
		return "", fmt.Errorf("unsupported PDS3 DATA_TYPE %q", pdsType)
	}
}

func nodeForType(pdsType string) (parquet.Node, error) {
	switch strings.ToUpper(strings.TrimSpace(pdsType)) {
	case "ASCII_INTEGER":
		return parquet.Int(64), nil
	case "ASCII_REAL":
		return parquet.Leaf(parquet.DoubleType), nil
	case "CHARACTER":
		return parquet.String(), nil
	case "TIME", "DATE":
		return parquet.Timestamp(parquet.Millisecond), nil
	default:
		return nil, fmt.Errorf("unsupported PDS3 DATA_TYPE %q", pdsType)
	}
}

// New creates a streaming Parquet Writer for the given output stream and PDS3 Label.
func New(out io.Writer, label *odl.Label) (*Writer, error) {
	schema, err := BuildSchema(label)
	if err != nil {
		return nil, err
	}

	cfg, err := parquet.NewWriterConfig(schema, parquet.Compression(&zstd.Codec{Level: zstd.SpeedDefault}))
	if err != nil {
		return nil, fmt.Errorf("parquet writer config: %w", err)
	}

	bindings := make([]colBinding, len(label.Columns))
	for i, col := range label.Columns {
		lc, ok := schema.Lookup(col.Name)
		if !ok {
			return nil, fmt.Errorf("column %q missing from generated schema", col.Name)
		}
		b := colBinding{
			col:         col,
			schemaIndex: lc.ColumnIndex,
			hasMissing:  col.MissingConstant != "",
		}
		if b.hasMissing {
			if iv, err := strconv.ParseInt(col.MissingConstant, 10, 64); err == nil {
				b.missingInt = iv
				b.hasMissInt = true
			}
			if fv, err := strconv.ParseFloat(col.MissingConstant, 64); err == nil {
				b.missingFlt = fv
				b.hasMissFlt = true
			}
		}
		bindings[i] = b
	}

	return &Writer{
		schema:   schema,
		pw:       parquet.NewWriter(out, cfg),
		rb:       parquet.NewRowBuilder(schema),
		bindings: bindings,
		batch:    make([]parquet.Row, 0, 1024),
	}, nil
}

// Schema returns the underlying Parquet schema.
func (w *Writer) Schema() *parquet.Schema {
	return w.schema
}

// WriteRow parses and buffers a single row of trimmed ASCII field slices.
// Any field-level parse error is returned as a reader.RowError.
func (w *Writer) WriteRow(rowNum int, fields [][]byte) error {
	if len(fields) != len(w.bindings) {
		return fmt.Errorf("row %d: got %d fields, want %d", rowNum, len(fields), len(w.bindings))
	}

	w.rb.Reset()
	for i, b := range w.bindings {
		val, err := parseField(b, fields[i])
		if err != nil {
			return reader.RowError{
				RowNumber: rowNum,
				Column:    b.col.Name,
				RawValue:  string(fields[i]),
				Reason:    err.Error(),
			}
		}
		if !val.IsNull() {
			w.rb.Add(b.schemaIndex, val)
		}
	}

	row := w.rb.Row()
	copied := make(parquet.Row, len(row))
	copy(copied, row)
	w.batch = append(w.batch, copied)

	if len(w.batch) >= cap(w.batch) {
		return w.flush()
	}
	return nil
}

// Close flushes buffered rows and finalizes the Parquet footer.
func (w *Writer) Close() error {
	if err := w.flush(); err != nil {
		_ = w.pw.Close()
		return err
	}
	return w.pw.Close()
}

func (w *Writer) flush() error {
	if len(w.batch) == 0 {
		return nil
	}
	if _, err := w.pw.WriteRows(w.batch); err != nil {
		return fmt.Errorf("write parquet rows: %w", err)
	}
	w.batch = w.batch[:0]
	return nil
}

func parseField(b colBinding, raw []byte) (parquet.Value, error) {
	if len(raw) == 0 {
		return parquet.NullValue(), nil
	}

	s := string(raw)
	if b.hasMissing && s == b.col.MissingConstant {
		return parquet.NullValue(), nil
	}

	switch strings.ToUpper(strings.TrimSpace(b.col.DataType)) {
	case "ASCII_INTEGER":
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return parquet.Value{}, fmt.Errorf("invalid ASCII_INTEGER: %w", err)
		}
		if b.hasMissInt && v == b.missingInt {
			return parquet.NullValue(), nil
		}
		return parquet.Int64Value(v), nil

	case "ASCII_REAL":
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return parquet.Value{}, fmt.Errorf("invalid ASCII_REAL: %w", err)
		}
		if b.hasMissFlt && v == b.missingFlt {
			return parquet.NullValue(), nil
		}
		return parquet.DoubleValue(v), nil

	case "CHARACTER":
		return parquet.ByteArrayValue([]byte(s)), nil

	case "TIME", "DATE":
		t, err := parsePDSTimestamp(s)
		if err != nil {
			return parquet.Value{}, err
		}
		return parquet.Int64Value(t.UnixMilli()), nil

	default:
		return parquet.Value{}, fmt.Errorf("unsupported DATA_TYPE %q", b.col.DataType)
	}
}

var timestampLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02T15:04:05.999999999",
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02 15:04:05",
	"2006-01-02",
	"2006-002T15:04:05.999999999Z",
	"2006-002T15:04:05Z",
	"2006-002T15:04:05.999999999",
	"2006-002T15:04:05",
	"2006-002",
}

func parsePDSTimestamp(s string) (time.Time, error) {
	for _, layout := range timestampLayouts {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t.UTC(), nil
		}
	}

	// Legacy Fortran/telemetry formatting occasionally rounds 59.999x seconds to :60(.000).
	if normalized, ok := replaceSecond60(s); ok {
		for _, layout := range timestampLayouts {
			if t, err := time.ParseInLocation(layout, normalized, time.UTC); err == nil {
				return t.UTC().Add(time.Second), nil
			}
		}
	}

	return time.Time{}, fmt.Errorf("unrecognized PDS3 TIME/DATE %q", s)
}

func replaceSecond60(s string) (string, bool) {
	// Look for HH:MM:60 (two digits, ':', two digits, ':60') so we don't touch dates.
	for i := 0; i+8 <= len(s); i++ {
		if s[i+2] == ':' && s[i+5] == ':' && s[i+6] == '6' && s[i+7] == '0' &&
			isDigit(s[i]) && isDigit(s[i+1]) && isDigit(s[i+3]) && isDigit(s[i+4]) {
			if i+8 == len(s) || !isDigit(s[i+8]) {
				return s[:i+6] + "59" + s[i+8:], true
			}
		}
	}
	return "", false
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}
