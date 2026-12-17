package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/parquet-go/parquet-go"
)

func TestCLIPDS4MavenFixture(t *testing.T) {
	xmlPath := filepath.Join("..", "..", "fixtures", "pds4_real", "mvn_mag_l2_2014283ss1s_20141010_v01_r01.xml")

	if err := run([]string{"inspect", xmlPath}); err != nil {
		t.Fatalf("inspect pds4 failed: %v", err)
	}

	outDir := t.TempDir()
	outParquet := filepath.Join(outDir, "mvn_sample.parquet")

	if err := run([]string{
		"convert",
		xmlPath,
		outParquet,
		"--sidecar",
	}); err != nil {
		t.Fatalf("convert pds4 failed: %v", err)
	}

	pf, err := parquet.OpenFile(mustOpen(t, outParquet), fileSize(t, outParquet))
	if err != nil {
		t.Fatalf("parquet.OpenFile() error: %v", err)
	}
	if pf.NumRows() != 100 {
		t.Fatalf("NumRows = %d, want 100", pf.NumRows())
	}

	for _, name := range []string{"mvn_sample.parquet", "mvn_sample.metadata.json", "SHA256SUMS"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Errorf("expected output file %s: %v", name, err)
		}
	}
}

func mustOpen(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func fileSize(t *testing.T, path string) int64 {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	return fi.Size()
}
