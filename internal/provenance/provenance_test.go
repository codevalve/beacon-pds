package provenance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/codevalve/beacon-pds/internal/odl"
	"github.com/codevalve/beacon-pds/internal/reader"
)

func TestWriteSidecarAndSHA256SUMS(t *testing.T) {
	dir := t.TempDir()
	lblPath := filepath.Join(dir, "P10.LBL")
	tabPath := filepath.Join(dir, "P10.TAB")
	pqPath := filepath.Join(dir, "p10.parquet")

	for _, p := range []string{lblPath, tabPath, pqPath} {
		if err := os.WriteFile(p, []byte("sample-"+filepath.Base(p)), 0o644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
	}

	lbl := &odl.Label{
		RecordBytes:      52,
		Rows:             10,
		DataSetID:        "P10-J-MAG-4-SUMM-1HR-V1.0",
		CoordinateSystem: "RTN",
		Columns: []odl.Column{
			{Number: 1, Name: "B_R", DataType: "ASCII_REAL", StartByte: 1, Bytes: 10, Unit: "NANOTESLA", MissingConstant: "-9999.99"},
		},
	}

	meta, err := BuildMetadata(lbl, lblPath, tabPath, pqPath, "https://pds-ppi.igpp.ucla.edu/example", reader.Stats{
		TotalRows:    10,
		AcceptedRows: 9,
		RejectedRows: 1,
	})
	if err != nil {
		t.Fatalf("BuildMetadata() error: %v", err)
	}

	sidecarPath, err := WriteSidecar(pqPath, meta)
	if err != nil {
		t.Fatalf("WriteSidecar() error: %v", err)
	}
	if filepath.Base(sidecarPath) != "p10.metadata.json" {
		t.Errorf("unexpected sidecar name: %s", sidecarPath)
	}

	raw, err := os.ReadFile(sidecarPath)
	if err != nil {
		t.Fatalf("read sidecar: %v", err)
	}
	var decoded Metadata
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal sidecar: %v", err)
	}
	if decoded.Source.CoordinateSystem != "RTN" || decoded.Stats.RejectedRows != 1 {
		t.Errorf("unexpected decoded metadata: %+v", decoded)
	}
	if len(decoded.Checksums) != 3 {
		t.Errorf("expected 3 checksums, got %d", len(decoded.Checksums))
	}

	manifestPath, err := WriteSHA256SUMS(dir, []string{lblPath, tabPath, pqPath, sidecarPath})
	if err != nil {
		t.Fatalf("WriteSHA256SUMS() error: %v", err)
	}
	manifestBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read SHA256SUMS: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(manifestBytes)), "\n")
	if len(lines) != 4 {
		t.Errorf("expected 4 lines in SHA256SUMS, got %d", len(lines))
	}
}
