package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/parquet-go/parquet-go"
)

func TestCLIInspectAndConvertFixture(t *testing.T) {
	lblPath := filepath.Join("..", "..", "fixtures", "P10_MAG_1HR.LBL")

	if err := run([]string{"inspect", lblPath}); err != nil {
		t.Fatalf("inspect failed: %v", err)
	}

	outDir := t.TempDir()
	outParquet := filepath.Join(outDir, "p10_mag_1hr.parquet")

	if err := run([]string{
		"convert",
		lblPath,
		outParquet,
		"--sidecar",
		"--source-url", "https://pds-ppi.igpp.ucla.edu/example",
	}); err != nil {
		t.Fatalf("convert failed: %v", err)
	}

	pf, err := parquet.OpenFile(mustOpen(t, outParquet), fileSize(t, outParquet))
	if err != nil {
		t.Fatalf("parquet.OpenFile() error: %v", err)
	}
	if pf.NumRows() != 4 {
		t.Fatalf("NumRows = %d, want 4", pf.NumRows())
	}

	for _, name := range []string{"p10_mag_1hr.parquet", "p10_mag_1hr.metadata.json", "SHA256SUMS"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Errorf("expected output file %s: %v", name, err)
		}
	}
}

func TestCLIPioneer11SampleFixture(t *testing.T) {
	lblPath := filepath.Join("..", "..", "fixtures", "p11_real", "P11_HVM_JUP_ENC_1MIN.LBL")

	if err := run([]string{"inspect", lblPath}); err != nil {
		t.Fatalf("inspect p11 failed: %v", err)
	}

	outDir := t.TempDir()
	outParquet := filepath.Join(outDir, "p11_sample.parquet")

	if err := run([]string{
		"convert",
		lblPath,
		outParquet,
		"--max-rows", "100",
		"--sidecar",
	}); err != nil {
		t.Fatalf("convert p11 failed: %v", err)
	}

	pf, err := parquet.OpenFile(mustOpen(t, outParquet), fileSize(t, outParquet))
	if err != nil {
		t.Fatalf("parquet.OpenFile() error: %v", err)
	}
	if pf.NumRows() != 100 {
		t.Fatalf("NumRows = %d, want 100", pf.NumRows())
	}
}

func TestCLIVoyager1SampleFixture(t *testing.T) {
	lblPath := filepath.Join("..", "..", "fixtures", "vg1_real", "VG1MAG_1HR_1977_1989.LBL")

	if err := run([]string{"inspect", lblPath}); err != nil {
		t.Fatalf("inspect vg1 failed: %v", err)
	}

	outDir := t.TempDir()
	outParquet := filepath.Join(outDir, "vg1_sample.parquet")

	if err := run([]string{
		"convert",
		lblPath,
		outParquet,
		"--max-rows", "100",
		"--sidecar",
	}); err != nil {
		t.Fatalf("convert vg1 failed: %v", err)
	}

	pf, err := parquet.OpenFile(mustOpen(t, outParquet), fileSize(t, outParquet))
	if err != nil {
		t.Fatalf("parquet.OpenFile() error: %v", err)
	}
	if pf.NumRows() != 100 {
		t.Fatalf("NumRows = %d, want 100", pf.NumRows())
	}
}

func TestCLIVoyager2SampleFixture(t *testing.T) {
	lblPath := filepath.Join("..", "..", "fixtures", "vg2_real", "VG2MAG_1HR_1990_2004.LBL")

	if err := run([]string{"inspect", lblPath}); err != nil {
		t.Fatalf("inspect vg2 failed: %v", err)
	}

	outDir := t.TempDir()
	outParquet := filepath.Join(outDir, "vg2_sample.parquet")

	if err := run([]string{
		"convert",
		lblPath,
		outParquet,
		"--max-rows", "100",
		"--sidecar",
	}); err != nil {
		t.Fatalf("convert vg2 failed: %v", err)
	}

	pf, err := parquet.OpenFile(mustOpen(t, outParquet), fileSize(t, outParquet))
	if err != nil {
		t.Fatalf("parquet.OpenFile() error: %v", err)
	}
	if pf.NumRows() != 100 {
		t.Fatalf("NumRows = %d, want 100", pf.NumRows())
	}
}

func TestCLICassiniSampleFixture(t *testing.T) {
	lblPath := filepath.Join("..", "..", "fixtures", "co_real", "2004_FGM_KRTP_1M.LBL")

	if err := run([]string{"inspect", lblPath}); err != nil {
		t.Fatalf("inspect cassini failed: %v", err)
	}

	outDir := t.TempDir()
	outParquet := filepath.Join(outDir, "co_sample.parquet")

	if err := run([]string{
		"convert",
		lblPath,
		outParquet,
		"--max-rows", "100",
		"--sidecar",
	}); err != nil {
		t.Fatalf("convert cassini failed: %v", err)
	}

	pf, err := parquet.OpenFile(mustOpen(t, outParquet), fileSize(t, outParquet))
	if err != nil {
		t.Fatalf("parquet.OpenFile() error: %v", err)
	}
	if pf.NumRows() != 100 {
		t.Fatalf("NumRows = %d, want 100", pf.NumRows())
	}
}

func TestCLIGalileoFixture(t *testing.T) {
	lblPath := filepath.Join("..", "..", "fixtures", "go_real", "GASPRA_SUMM_RTN.LBL")

	if err := run([]string{"inspect", lblPath}); err != nil {
		t.Fatalf("inspect galileo failed: %v", err)
	}

	outDir := t.TempDir()
	outParquet := filepath.Join(outDir, "go_gaspra.parquet")

	if err := run([]string{
		"convert",
		lblPath,
		outParquet,
		"--sidecar",
	}); err != nil {
		t.Fatalf("convert galileo failed: %v", err)
	}

	pf, err := parquet.OpenFile(mustOpen(t, outParquet), fileSize(t, outParquet))
	if err != nil {
		t.Fatalf("parquet.OpenFile() error: %v", err)
	}
	if pf.NumRows() != 653 {
		t.Fatalf("NumRows = %d, want 653", pf.NumRows())
	}
}

func TestCLIMessengerFixture(t *testing.T) {
	lblPath := filepath.Join("..", "..", "fixtures", "mess_real", "MAGMSOSCIAVG11082_60_V08.LBL")

	if err := run([]string{"inspect", lblPath}); err != nil {
		t.Fatalf("inspect messenger failed: %v", err)
	}

	outDir := t.TempDir()
	outParquet := filepath.Join(outDir, "mess_mso.parquet")

	if err := run([]string{
		"convert",
		lblPath,
		outParquet,
		"--sidecar",
	}); err != nil {
		t.Fatalf("convert messenger failed: %v", err)
	}

	pf, err := parquet.OpenFile(mustOpen(t, outParquet), fileSize(t, outParquet))
	if err != nil {
		t.Fatalf("parquet.OpenFile() error: %v", err)
	}
	if pf.NumRows() != 504 {
		t.Fatalf("NumRows = %d, want 504", pf.NumRows())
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
