package reader

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"

	"github.com/codevalve/beacon-pds/internal/odl"
)

// RowError describes a validation or parsing failure for a single ASCII table row.
type RowError struct {
	RowNumber int    `json:"row_number"`
	Column    string `json:"column,omitempty"`
	RawValue  string `json:"raw_value,omitempty"`
	Reason    string `json:"reason"`
}

func (e RowError) Error() string {
	if e.Column != "" {
		return fmt.Sprintf("row %d, column %q (%q): %s", e.RowNumber, e.Column, e.RawValue, e.Reason)
	}
	return fmt.Sprintf("row %d: %s", e.RowNumber, e.Reason)
}

// Stats summarizes the rows processed by Stream.
type Stats struct {
	TotalRows    int `json:"total_rows"`
	AcceptedRows int `json:"accepted_rows"`
	RejectedRows int `json:"rejected_rows"`
}

// Options configures how fixed-width records are validated and streamed.
type Options struct {
	// MaxRows, if > 0, stops streaming after reading at most MaxRows data rows.
	MaxRows int
	// OnReject, if non-nil, is called for each row that fails width or field
	// validation instead of aborting the stream immediately.
	OnReject func(RowError) error
}

// Stream reads fixed-width ASCII rows from r according to label, slicing each
// column using its 1-indexed START_BYTE and BYTES offsets without loading the
// entire file into memory.
//
// The fields slice passed to onRow is reused across rows; callers must not
// retain references to the underlying byte slices after onRow returns.
func Stream(r io.Reader, label *odl.Label, opts Options, onRow func(rowNum int, fields [][]byte) error) (Stats, error) {
	if label == nil {
		return Stats{}, fmt.Errorf("nil label")
	}
	if label.RecordBytes <= 0 {
		return Stats{}, fmt.Errorf("invalid RECORD_BYTES %d", label.RecordBytes)
	}
	if len(label.Columns) == 0 {
		return Stats{}, fmt.Errorf("label defines no columns")
	}

	for _, col := range label.Columns {
		end := col.StartByte - 1 + col.Bytes
		if col.StartByte <= 0 || col.Bytes <= 0 || end > label.RecordBytes {
			return Stats{}, fmt.Errorf("column %q [%d..%d] exceeds RECORD_BYTES (%d)",
				col.Name, col.StartByte, end, label.RecordBytes)
		}
	}

	if label.TableOffsetBytes > 0 {
		if _, err := io.CopyN(io.Discard, r, label.TableOffsetBytes); err != nil {
			return Stats{}, fmt.Errorf("skip %d header bytes: %w", label.TableOffsetBytes, err)
		}
	}

	br := bufio.NewReaderSize(r, 64*1024)
	for rec := 1; rec < label.TableStartRecord; rec++ {
		if _, err := br.ReadBytes('\n'); err != nil {
			return Stats{}, fmt.Errorf("skip header record %d: %w", rec, err)
		}
	}

	fields := make([][]byte, len(label.Columns))
	var stats Stats

	for {
		if opts.MaxRows > 0 && stats.TotalRows >= opts.MaxRows {
			break
		}
		line, err := br.ReadBytes('\n')
		if len(line) == 0 && errors.Is(err, io.EOF) {
			break
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return stats, fmt.Errorf("read row %d: %w", stats.TotalRows+1, err)
		}

		stats.TotalRows++
		rowNum := stats.TotalRows

		if len(line) != label.RecordBytes {
			rowErr := RowError{
				RowNumber: rowNum,
				Reason:    fmt.Sprintf("record length %d does not match RECORD_BYTES %d", len(line), label.RecordBytes),
			}
			if handleErr := handleReject(opts, rowErr); handleErr != nil {
				return stats, handleErr
			}
			stats.RejectedRows++
			if errors.Is(err, io.EOF) {
				break
			}
			continue
		}

		for i, col := range label.Columns {
			start := col.StartByte - 1
			end := start + col.Bytes
			fields[i] = bytes.TrimSpace(line[start:end])
		}

		if rowErr := onRow(rowNum, fields); rowErr != nil {
			var re RowError
			if errors.As(rowErr, &re) {
				if re.RowNumber == 0 {
					re.RowNumber = rowNum
				}
				if handleErr := handleReject(opts, re); handleErr != nil {
					return stats, handleErr
				}
				stats.RejectedRows++
			} else {
				return stats, rowErr
			}
		} else {
			stats.AcceptedRows++
		}

		if errors.Is(err, io.EOF) {
			break
		}
	}

	return stats, nil
}

func handleReject(opts Options, rowErr RowError) error {
	if opts.OnReject != nil {
		return opts.OnReject(rowErr)
	}
	return rowErr
}
