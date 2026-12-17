package odl

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Label represents the parsed metadata from a PDS3 ODL .LBL or PDS4 XML label.
type Label struct {
	RecordBytes      int
	Delimiter        string // Non-empty for delimited tables (e.g. ",", "\t")
	TableFile        string // Parsed from ^TABLE if present (e.g. "P10_MAG.TAB")
	TableStartRecord int    // 1-indexed starting record from ^TABLE tuple, default 1
	TableOffsetBytes int64  // Optional byte offset before record 1 (used by PDS4 Table_Character / Table_Delimited)
	Rows             int
	DataSetID        string
	ProductID        string
	CoordinateSystem string
	Columns          []Column
}

// Column represents a single COLUMN object inside a PDS3 ASCII table label.
type Column struct {
	Number          int
	Name            string
	DataType        string
	StartByte       int // 1-indexed per PDS3 specification
	Bytes           int
	Items           int
	ItemBytes       int
	ItemOffset      int
	Unit            string
	MissingConstant string // Kept as raw string so callers can match int/float/string sentinels
	Description     string
}

// ParseFile reads and parses a PDS3 .LBL file from disk, resolving any
// ^STRUCTURE format files relative to the label's directory.
func ParseFile(path string) (*Label, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open label %q: %w", path, err)
	}
	defer f.Close()
	return parse(f, filepath.Dir(path))
}

// Parse reads a PDS3 ODL stream and extracts table dimensions and COLUMN definitions.
func Parse(r io.Reader) (*Label, error) {
	return parse(r, "")
}

func parse(r io.Reader, baseDir string) (*Label, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read label: %w", err)
	}

	cleaned := stripComments(string(data))
	label := &Label{TableStartRecord: 1}

	var (
		inColumn  bool
		colDepth  int
		curCol    Column
		rowBytes  int
		structRef string
	)

	lines := splitStatements(cleaned)
	for _, stmt := range lines {
		key, val, ok := splitKV(stmt)
		if !ok {
			if strings.EqualFold(strings.TrimSpace(stmt), "END") {
				break
			}
			continue
		}

		key = strings.ToUpper(strings.TrimSpace(key))
		val = strings.TrimSpace(val)

		switch key {
		case "OBJECT":
			if inColumn {
				colDepth++
				continue
			}
			if strings.EqualFold(val, "COLUMN") {
				inColumn = true
				colDepth = 1
				curCol = Column{}
			}
			continue

		case "END_OBJECT":
			if inColumn {
				colDepth--
				if colDepth == 0 && (val == "" || strings.EqualFold(val, "COLUMN")) {
					if err := validateColumn(curCol); err != nil {
						return nil, fmt.Errorf("column %q: %w", curCol.Name, err)
					}
					label.Columns = append(label.Columns, expandColumnItems(curCol)...)
					inColumn = false
				}
			}
			continue
		}

		if inColumn {
			if colDepth == 1 {
				if err := applyColumnField(&curCol, key, val); err != nil {
					return nil, fmt.Errorf("column %q field %s: %w", curCol.Name, key, err)
				}
			}
			continue
		}

		// Top-level and TABLE-level fields
		switch key {
		case "RECORD_BYTES":
			n, err := parseInt(val)
			if err != nil {
				return nil, fmt.Errorf("invalid RECORD_BYTES %q: %w", val, err)
			}
			label.RecordBytes = n
		case "ROW_BYTES":
			n, err := parseInt(val)
			if err != nil {
				return nil, fmt.Errorf("invalid ROW_BYTES %q: %w", val, err)
			}
			rowBytes = n
		case "ROWS":
			n, err := parseInt(val)
			if err != nil {
				return nil, fmt.Errorf("invalid ROWS %q: %w", val, err)
			}
			label.Rows = n
		case "^TABLE", "^ASCII_TABLE":
			file, startRec, offsetBytes, err := parsePointer(val)
			if err != nil {
				return nil, fmt.Errorf("invalid %s %q: %w", key, val, err)
			}
			label.TableFile = file
			label.TableStartRecord = startRec
			label.TableOffsetBytes = offsetBytes
		case "^STRUCTURE":
			structRef = unquote(val)
		case "DATA_SET_ID":
			label.DataSetID = unquote(val)
		case "PRODUCT_ID":
			label.ProductID = unquote(val)
		case "COORDINATE_SYSTEM_NAME", "COORDINATE_SYSTEM_ID":
			if label.CoordinateSystem == "" {
				label.CoordinateSystem = unquote(val)
			}
		}
	}

	if inColumn {
		return nil, fmt.Errorf("unterminated OBJECT = COLUMN block (missing END_OBJECT = COLUMN)")
	}
	if label.RecordBytes <= 0 && rowBytes > 0 {
		label.RecordBytes = rowBytes
	}
	if structRef != "" && len(label.Columns) == 0 && baseDir != "" {
		cols, err := parseStructureColumns(filepath.Join(baseDir, structRef))
		if err != nil {
			return nil, fmt.Errorf("load ^STRUCTURE %q: %w", structRef, err)
		}
		label.Columns = append(label.Columns, cols...)
	}
	if label.RecordBytes <= 0 {
		return nil, fmt.Errorf("missing or invalid RECORD_BYTES")
	}

	return label, nil
}

func parseStructureColumns(path string) ([]Column, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cleaned := stripComments(string(data))
	var (
		cols     []Column
		inColumn bool
		colDepth int
		curCol   Column
	)
	for _, stmt := range splitStatements(cleaned) {
		key, val, ok := splitKV(stmt)
		if !ok {
			continue
		}
		key = strings.ToUpper(strings.TrimSpace(key))
		val = strings.TrimSpace(val)
		switch key {
		case "OBJECT":
			if inColumn {
				colDepth++
				continue
			}
			if strings.EqualFold(val, "COLUMN") {
				inColumn = true
				colDepth = 1
				curCol = Column{}
			}
		case "END_OBJECT":
			if inColumn {
				colDepth--
				if colDepth == 0 && (val == "" || strings.EqualFold(val, "COLUMN")) {
					if err := validateColumn(curCol); err != nil {
						return nil, fmt.Errorf("column %q: %w", curCol.Name, err)
					}
					cols = append(cols, expandColumnItems(curCol)...)
					inColumn = false
				}
			}
		default:
			if inColumn && colDepth == 1 {
				if err := applyColumnField(&curCol, key, val); err != nil {
					return nil, fmt.Errorf("column %q field %s: %w", curCol.Name, key, err)
				}
			}
		}
	}
	if inColumn {
		return nil, fmt.Errorf("unterminated OBJECT = COLUMN in %q", path)
	}
	return cols, nil
}

func applyColumnField(col *Column, key, val string) error {
	switch key {
	case "COLUMN_NUMBER":
		n, err := parseInt(val)
		if err != nil {
			return err
		}
		col.Number = n
	case "NAME":
		col.Name = unquote(val)
	case "DATA_TYPE":
		col.DataType = strings.ToUpper(unquote(val))
	case "START_BYTE":
		n, err := parseInt(val)
		if err != nil {
			return err
		}
		col.StartByte = n
	case "BYTES":
		n, err := parseInt(val)
		if err != nil {
			return err
		}
		col.Bytes = n
	case "ITEMS":
		n, err := parseInt(val)
		if err != nil {
			return err
		}
		col.Items = n
	case "ITEM_BYTES":
		n, err := parseInt(val)
		if err != nil {
			return err
		}
		col.ItemBytes = n
	case "ITEM_OFFSET":
		n, err := parseInt(val)
		if err != nil {
			return err
		}
		col.ItemOffset = n
	case "UNIT":
		col.Unit = unquote(val)
	case "MISSING_CONSTANT":
		col.MissingConstant = unquote(val)
	case "DESCRIPTION":
		col.Description = normalizeWhitespace(unquote(val))
	}
	return nil
}

func validateColumn(col Column) error {
	if col.Name == "" {
		return fmt.Errorf("missing NAME")
	}
	if col.StartByte <= 0 {
		return fmt.Errorf("invalid START_BYTE %d (must be 1-indexed positive)", col.StartByte)
	}
	if col.Bytes <= 0 {
		return fmt.Errorf("invalid BYTES %d", col.Bytes)
	}
	if col.DataType == "" {
		return fmt.Errorf("missing DATA_TYPE")
	}
	return nil
}

// stripComments removes PDS3 /* ... */ block comments while preserving quoted strings.
func stripComments(s string) string {
	var b strings.Builder
	b.Grow(len(s))

	inQuote := false
	inComment := false

	for i := 0; i < len(s); i++ {
		if inComment {
			if s[i] == '*' && i+1 < len(s) && s[i+1] == '/' {
				inComment = false
				i++
			}
			continue
		}
		if s[i] == '"' {
			inQuote = !inQuote
			b.WriteByte(s[i])
			continue
		}
		if !inQuote && s[i] == '/' && i+1 < len(s) && s[i+1] == '*' {
			inComment = true
			i++
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// splitStatements splits ODL text into logical KEY = VALUE statements,
// keeping multi-line quoted strings and {...} sets intact.
func splitStatements(s string) []string {
	var (
		stmts      []string
		cur        strings.Builder
		inQuote    bool
		braceDepth int
	)

	s = strings.ReplaceAll(s, "\r\n", "\n")
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '"' {
			inQuote = !inQuote
			cur.WriteByte(ch)
			continue
		}
		if !inQuote {
			if ch == '{' {
				braceDepth++
			} else if ch == '}' && braceDepth > 0 {
				braceDepth--
			}
		}
		if ch == '\n' && !inQuote && braceDepth == 0 {
			if line := strings.TrimSpace(cur.String()); line != "" {
				stmts = append(stmts, line)
			}
			cur.Reset()
			continue
		}
		cur.WriteByte(ch)
	}
	if line := strings.TrimSpace(cur.String()); line != "" {
		stmts = append(stmts, line)
	}
	return stmts
}

func splitKV(stmt string) (key, val string, ok bool) {
	idx := strings.IndexByte(stmt, '=')
	if idx < 0 {
		return "", "", false
	}
	return stmt[:idx], stmt[idx+1:], true
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	return s
}

func parseInt(s string) (int, error) {
	return strconv.Atoi(strings.TrimSpace(s))
}

func normalizeWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// expandColumnItems expands a multi-item PDS3 COLUMN (ITEMS > 1) into
// sequential scalar columns named <NAME>_1 .. <NAME>_N.
func expandColumnItems(col Column) []Column {
	if col.Items <= 1 {
		return []Column{col}
	}
	itemBytes := col.ItemBytes
	if itemBytes <= 0 {
		itemBytes = col.Bytes / col.Items
	}
	stride := col.ItemOffset
	if stride <= 0 {
		stride = itemBytes
	}

	out := make([]Column, col.Items)
	for i := 0; i < col.Items; i++ {
		c := col
		c.Name = fmt.Sprintf("%s_%d", col.Name, i+1)
		c.StartByte = col.StartByte + i*stride
		c.Bytes = itemBytes
		c.Items = 0
		c.ItemBytes = 0
		c.ItemOffset = 0
		out[i] = c
	}
	return out
}

// parsePointer parses PDS3 pointer values such as "FILE.TAB", ("FILE.TAB", 12),
// or ("FILE.TAB", 18070 <BYTES>).
func parsePointer(val string) (file string, startRecord int, offsetBytes int64, err error) {
	val = strings.TrimSpace(val)
	if !strings.HasPrefix(val, "(") {
		return unquote(val), 1, 0, nil
	}
	inner := strings.TrimSuffix(strings.TrimPrefix(val, "("), ")")
	parts := strings.Split(inner, ",")
	if len(parts) < 2 {
		return unquote(parts[0]), 1, 0, nil
	}
	file = unquote(parts[0])
	rest := strings.TrimSpace(parts[1])
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return file, 1, 0, nil
	}
	n, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil || n <= 0 {
		return "", 0, 0, fmt.Errorf("invalid pointer offset %q", parts[1])
	}
	if strings.Contains(strings.ToUpper(rest), "<BYTES>") {
		return file, 1, n - 1, nil
	}
	return file, int(n), 0, nil
}
