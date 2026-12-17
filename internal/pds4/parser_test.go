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
