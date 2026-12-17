package provenance

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/codevalve/beacon-pds/internal/odl"
	"github.com/codevalve/beacon-pds/internal/parquetwriter"
	"github.com/codevalve/beacon-pds/internal/reader"
)

// Metadata is the companion <dataset>.metadata.json provenance sidecar.
type Metadata struct {
	Tool        string            `json:"tool"`
	Version     string            `json:"version"`
	GeneratedAt string            `json:"generated_at"`
	Source      SourceInfo        `json:"source"`
	Stats       reader.Stats      `json:"stats"`
	Checksums   map[string]string `json:"sha256_checksums"`
	Columns     []ColumnMetadata  `json:"columns"`
}

// SourceInfo records the origin of the PDS3 label and data table.
type SourceInfo struct {
	LabelFile        string `json:"label_file"`
	DataFile         string `json:"data_file"`
	SourceURL        string `json:"source_url,omitempty"`
	DataSetID        string `json:"data_set_id,omitempty"`
	ProductID        string `json:"product_id,omitempty"`
	CoordinateSystem string `json:"coordinate_system,omitempty"`
	RecordBytes      int    `json:"record_bytes"`
	DeclaredRows     int    `json:"declared_rows,omitempty"`
}

// ColumnMetadata preserves PDS3 schema, units, sentinels, and descriptions.
type ColumnMetadata struct {
	Number          int    `json:"column_number,omitempty"`
	Name            string `json:"name"`
	PDSDataType     string `json:"pds_data_type"`
	ParquetType     string `json:"parquet_type"`
	StartByte       int    `json:"start_byte"`
	Bytes           int    `json:"bytes"`
	Unit            string `json:"unit,omitempty"`
	MissingConstant string `json:"missing_constant,omitempty"`
	Description     string `json:"description,omitempty"`
}

// BuildMetadata constructs a provenance Metadata record from the parsed label,
// conversion stats, and file paths.
func BuildMetadata(label *odl.Label, labelPath, dataPath, parquetPath, sourceURL string, stats reader.Stats) (Metadata, error) {
	checksums := make(map[string]string)
	for _, p := range []string{labelPath, dataPath, parquetPath} {
		if p == "" {
			continue
		}
		sum, err := HashFile(p)
		if err != nil {
			return Metadata{}, err
		}
		checksums[filepath.Base(p)] = sum
	}

	cols := make([]ColumnMetadata, len(label.Columns))
	for i, c := range label.Columns {
		pqType, err := parquetwriter.ParquetTypeName(c.DataType)
		if err != nil {
			pqType = "UNKNOWN"
		}
		cols[i] = ColumnMetadata{
			Number:          c.Number,
			Name:            c.Name,
			PDSDataType:     c.DataType,
			ParquetType:     pqType,
			StartByte:       c.StartByte,
			Bytes:           c.Bytes,
			Unit:            c.Unit,
			MissingConstant: c.MissingConstant,
			Description:     c.Description,
		}
	}

	return Metadata{
		Tool:        "pds32pq",
		Version:     "0.2.0",
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Source: SourceInfo{
			LabelFile:        filepath.Base(labelPath),
			DataFile:         filepath.Base(dataPath),
			SourceURL:        sourceURL,
			DataSetID:        label.DataSetID,
			ProductID:        label.ProductID,
			CoordinateSystem: label.CoordinateSystem,
			RecordBytes:      label.RecordBytes,
			DeclaredRows:     label.Rows,
		},
		Stats:     stats,
		Checksums: checksums,
		Columns:   cols,
	}, nil
}

// SidecarPath returns the <dataset>.metadata.json path for a given .parquet output path.
func SidecarPath(parquetPath string) string {
	base := strings.TrimSuffix(parquetPath, filepath.Ext(parquetPath))
	return base + ".metadata.json"
}

// WriteSidecar writes the JSON provenance sidecar next to parquetPath and returns its path.
func WriteSidecar(parquetPath string, meta Metadata) (string, error) {
	outPath := SidecarPath(parquetPath)
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal metadata: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return "", fmt.Errorf("write sidecar %q: %w", outPath, err)
	}
	return outPath, nil
}

// WriteSHA256SUMS writes a standard SHA256SUMS manifest in dir for the given file paths.
func WriteSHA256SUMS(dir string, filePaths []string) (string, error) {
	var b strings.Builder
	for _, p := range filePaths {
		if p == "" {
			continue
		}
		sum, err := HashFile(p)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "%s  %s\n", sum, filepath.Base(p))
	}

	manifestPath := filepath.Join(dir, "SHA256SUMS")
	if err := os.WriteFile(manifestPath, []byte(b.String()), 0o644); err != nil {
		return "", fmt.Errorf("write SHA256SUMS: %w", err)
	}
	return manifestPath, nil
}

// HashFile computes the lowercase hex SHA-256 digest of a file.
func HashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open %q for hashing: %w", path, err)
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("hash %q: %w", path, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
