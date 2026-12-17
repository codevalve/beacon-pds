package pds4

import (
	"strings"
	"testing"
)

const samplePDS4XML = `<?xml version="1.0" encoding="UTF-8"?>
<Product_Observational xmlns="http://pds.nasa.gov/pds4/pds/v1">
  <Identification_Area>
    <logical_identifier>urn:nasa:pds:maven.mag.calibrated:data.ss:mvn_mag_test</logical_identifier>
  </Identification_Area>
  <File_Area_Observational>
    <File>
      <file_name>mvn_mag_test.sts</file_name>
    </File>
    <Table_Character>
      <offset unit="byte">10815</offset>
      <records>10</records>
      <Record_Character>
        <record_length unit="byte">60</record_length>
        <Field_Character>
          <name>UTC</name>
          <field_location unit="byte">1</field_location>
          <data_type>ASCII_Date_Time_YMD</data_type>
          <field_length unit="byte">20</field_length>
        </Field_Character>
        <Field_Character>
          <name>BX</name>
          <field_location unit="byte">22</field_location>
          <data_type>ASCII_Real</data_type>
          <field_length unit="byte">10</field_length>
          <unit>nT</unit>
          <Special_Constants>
            <missing_constant>-9999.99</missing_constant>
          </Special_Constants>
          <description>Magnetic field X
                       component.</description>
        </Field_Character>
        <Field_Character>
          <name>QUALITY</name>
          <field_location unit="byte">33</field_location>
          <data_type>ASCII_Integer</data_type>
          <field_length unit="byte">4</field_length>
        </Field_Character>
      </Record_Character>
    </Table_Character>
  </File_Area_Observational>
</Product_Observational>
`

func TestParsePDS4XML(t *testing.T) {
	lbl, err := Parse(strings.NewReader(samplePDS4XML))
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if lbl.TableFile != "mvn_mag_test.sts" || lbl.TableOffsetBytes != 10815 || lbl.RecordBytes != 60 || lbl.Rows != 10 {
		t.Fatalf("unexpected label metadata: %+v", lbl)
	}
	if lbl.ProductID != "mvn_mag_test" {
		t.Errorf("ProductID = %q, want mvn_mag_test", lbl.ProductID)
	}
	if len(lbl.Columns) != 3 {
		t.Fatalf("len(Columns) = %d, want 3", len(lbl.Columns))
	}
	if lbl.Columns[0].DataType != "TIME" || lbl.Columns[1].DataType != "ASCII_REAL" || lbl.Columns[2].DataType != "ASCII_INTEGER" {
		t.Errorf("unexpected mapped types: %+v", lbl.Columns)
	}
	if lbl.Columns[1].MissingConstant != "-9999.99" || lbl.Columns[1].Unit != "nT" {
		t.Errorf("unexpected col[1] unit/missing: %+v", lbl.Columns[1])
	}
	if lbl.Columns[1].Description != "Magnetic field X component." {
		t.Errorf("unexpected col[1] description: %q", lbl.Columns[1].Description)
	}
}

func TestParsePDS4TableDelimited(t *testing.T) {
	xmlInput := `<?xml version="1.0" encoding="UTF-8"?>
<Product_Observational xmlns="http://pds.nasa.gov/pds4/pds/v1">
  <Identification_Area>
    <logical_identifier>urn:nasa:pds:example:data:csv_test</logical_identifier>
  </Identification_Area>
  <File_Area_Observational>
    <File>
      <file_name>example.csv</file_name>
    </File>
    <Table_Delimited>
      <offset unit="byte">42</offset>
      <records>5</records>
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
          <Special_Constants>
            <missing_constant>NaN</missing_constant>
          </Special_Constants>
        </Field_Delimited>
      </Record_Delimited>
    </Table_Delimited>
  </File_Area_Observational>
</Product_Observational>
`
	lbl, err := Parse(strings.NewReader(xmlInput))
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if lbl.Delimiter != "," || lbl.TableFile != "example.csv" || lbl.TableOffsetBytes != 42 || lbl.Rows != 5 {
		t.Fatalf("unexpected delimited label: %+v", lbl)
	}
	if len(lbl.Columns) != 2 || lbl.Columns[0].DataType != "TIME" || lbl.Columns[1].MissingConstant != "NaN" {
		t.Fatalf("unexpected delimited columns: %+v", lbl.Columns)
	}
}
