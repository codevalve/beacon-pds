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

func TestCLIPDS4DelimitedEndToEnd(t *testing.T) {
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "sample.csv")
	xmlPath := filepath.Join(dir, "sample.xml")
	outParquet := filepath.Join(dir, "sample.parquet")

	csvData := "TIME,B_MAG\n2021-01-01T00:00:00Z,12.5\n2021-01-01T00:01:00Z,-999.9\n"
	if err := os.WriteFile(csvPath, []byte(csvData), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	xmlData := `<?xml version="1.0" encoding="UTF-8"?>
<Product_Observational xmlns="http://pds.nasa.gov/pds4/pds/v1">
  <Identification_Area>
    <logical_identifier>urn:nasa:pds:test:data:delim</logical_identifier>
  </Identification_Area>
  <File_Area_Observational>
    <File><file_name>sample.csv</file_name></File>
    <Table_Delimited>
      <offset unit="byte">11</offset>
      <records>2</records>
      <field_delimiter>Comma</field_delimiter>
      <Record_Delimited>
        <Field_Delimited>
          <name>TIME</name>
          <field_number>1</field_number>
          <data_type>ASCII_Date_Time_YMD_UTC</data_type>
        </Field_Delimited>
        <Field_Delimited>
          <name>B_MAG</name>
          <field_number>2</field_number>
          <data_type>ASCII_Real</data_type>
          <unit>nT</unit>
          <Special_Constants><missing_constant>-999.9</missing_constant></Special_Constants>
        </Field_Delimited>
      </Record_Delimited>
    </Table_Delimited>
  </File_Area_Observational>
</Product_Observational>`
	if err := os.WriteFile(xmlPath, []byte(xmlData), 0o644); err != nil {
		t.Fatalf("write xml: %v", err)
	}

	if err := run([]string{"inspect", xmlPath}); err != nil {
		t.Fatalf("inspect delimited failed: %v", err)
	}
	if err := run([]string{"convert", xmlPath, outParquet}); err != nil {
		t.Fatalf("convert delimited failed: %v", err)
	}

	pf, err := parquet.OpenFile(mustOpen(t, outParquet), fileSize(t, outParquet))
	if err != nil {
		t.Fatalf("parquet.OpenFile() error: %v", err)
	}
	if pf.NumRows() != 2 {
		t.Fatalf("NumRows = %d, want 2", pf.NumRows())
	}
}

func TestCLIPDS4JunoDelimitedFixture(t *testing.T) {
	lblxPath := filepath.Join("..", "..", "fixtures", "pds4_delim_real", "wav_2023-364T00-00-00_e-dens-i_v1.0.lblx")

	if err := run([]string{"inspect", lblxPath}); err != nil {
		t.Fatalf("inspect juno pds4 failed: %v", err)
	}

	outDir := t.TempDir()
	outParquet := filepath.Join(outDir, "juno_io.parquet")

	if err := run([]string{
		"convert",
		lblxPath,
		outParquet,
		"--sidecar",
	}); err != nil {
		t.Fatalf("convert juno pds4 failed: %v", err)
	}

	pf, err := parquet.OpenFile(mustOpen(t, outParquet), fileSize(t, outParquet))
	if err != nil {
		t.Fatalf("parquet.OpenFile() error: %v", err)
	}
	if pf.NumRows() != 16 {
		t.Fatalf("NumRows = %d, want 16", pf.NumRows())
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
