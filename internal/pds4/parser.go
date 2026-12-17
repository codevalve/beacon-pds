package pds4

import (
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/codevalve/beacon-pds/internal/odl"
)

type productObservational struct {
	IdentificationArea struct {
		LogicalIdentifier string `xml:"logical_identifier"`
		Title             string `xml:"title"`
	} `xml:"Identification_Area"`
	FileAreaObservational []fileAreaObservational `xml:"File_Area_Observational"`
}

type fileAreaObservational struct {
	File struct {
		FileName string `xml:"file_name"`
	} `xml:"File"`
	TableCharacter []tableCharacter `xml:"Table_Character"`
	TableDelimited []tableDelimited `xml:"Table_Delimited"`
}

type tableDelimited struct {
	Offset          int64           `xml:"offset"`
	Records         int             `xml:"records"`
	FieldDelimiter  string          `xml:"field_delimiter"`
	RecordDelimited recordDelimited `xml:"Record_Delimited"`
}

type recordDelimited struct {
	Fields []fieldDelimited `xml:"Field_Delimited"`
}

type fieldDelimited struct {
	Name             string `xml:"name"`
	FieldNumber      int    `xml:"field_number"`
	DataType         string `xml:"data_type"`
	Unit             string `xml:"unit"`
	Description      string `xml:"description"`
	SpecialConstants struct {
		MissingConstant string `xml:"missing_constant"`
	} `xml:"Special_Constants"`
}

type tableCharacter struct {
	Offset          int64           `xml:"offset"`
	Records         int             `xml:"records"`
	RecordCharacter recordCharacter `xml:"Record_Character"`
}

type recordCharacter struct {
	RecordLength int              `xml:"record_length"`
	Fields       []fieldCharacter `xml:"Field_Character"`
}

type fieldCharacter struct {
	Name             string `xml:"name"`
	FieldLocation    int    `xml:"field_location"`
	DataType         string `xml:"data_type"`
	FieldLength      int    `xml:"field_length"`
	Unit             string `xml:"unit"`
	Description      string `xml:"description"`
	SpecialConstants struct {
		MissingConstant string `xml:"missing_constant"`
	} `xml:"Special_Constants"`
}

// ParseFile reads and parses a PDS4 XML label file from disk.
func ParseFile(path string) (*odl.Label, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open PDS4 label %q: %w", path, err)
	}
	defer f.Close()
	return Parse(f)
}

// Parse reads a PDS4 Product_Observational XML stream and translates its
// first Table_Character definition into a normalized *odl.Label.
func Parse(r io.Reader) (*odl.Label, error) {
	var prod productObservational
	if err := xml.NewDecoder(r).Decode(&prod); err != nil {
		return nil, fmt.Errorf("decode PDS4 XML: %w", err)
	}

	var (
		foundFile  string
		foundTbl   *tableCharacter
		foundDelim *tableDelimited
	)
	for i := range prod.FileAreaObservational {
		fa := &prod.FileAreaObservational[i]
		if len(fa.TableCharacter) > 0 {
			foundFile = strings.TrimSpace(fa.File.FileName)
			foundTbl = &fa.TableCharacter[0]
			break
		}
		if len(fa.TableDelimited) > 0 {
			foundFile = strings.TrimSpace(fa.File.FileName)
			foundDelim = &fa.TableDelimited[0]
			break
		}
	}
	if foundTbl == nil && foundDelim == nil {
		return nil, fmt.Errorf("no Table_Character or Table_Delimited found in PDS4 XML label")
	}

	lid := strings.TrimSpace(prod.IdentificationArea.LogicalIdentifier)
	productID := lid
	if idx := strings.LastIndex(lid, ":"); idx >= 0 && idx+1 < len(lid) {
		productID = lid[idx+1:]
	}

	if foundDelim != nil {
		return buildDelimitedLabel(foundDelim, foundFile, lid, productID)
	}
	if foundTbl.RecordCharacter.RecordLength <= 0 {
		return nil, fmt.Errorf("missing or invalid Record_Character/record_length (%d)",
			foundTbl.RecordCharacter.RecordLength)
	}
	if len(foundTbl.RecordCharacter.Fields) == 0 {
		return nil, fmt.Errorf("Table_Character defines no Field_Character entries")
	}

	seenNames := make(map[string]int, len(foundTbl.RecordCharacter.Fields))
	cols := make([]odl.Column, 0, len(foundTbl.RecordCharacter.Fields))
	for i, f := range foundTbl.RecordCharacter.Fields {
		name := strings.TrimSpace(f.Name)
		if name == "" {
			return nil, fmt.Errorf("field %d: missing name", i+1)
		}
		seenNames[name]++
		if seenNames[name] > 1 {
			name = fmt.Sprintf("%s_%d", name, seenNames[name])
		}
		if f.FieldLocation <= 0 || f.FieldLength <= 0 {
			return nil, fmt.Errorf("field %q: invalid location=%d length=%d", name, f.FieldLocation, f.FieldLength)
		}
		pds3Type, err := mapPDS4Type(f.DataType)
		if err != nil {
			return nil, fmt.Errorf("field %q: %w", name, err)
		}
		cols = append(cols, odl.Column{
			Number:          i + 1,
			Name:            name,
			DataType:        pds3Type,
			StartByte:       f.FieldLocation,
			Bytes:           f.FieldLength,
			Unit:            strings.TrimSpace(f.Unit),
			MissingConstant: strings.TrimSpace(f.SpecialConstants.MissingConstant),
			Description:     strings.Join(strings.Fields(f.Description), " "),
		})
	}

	return &odl.Label{
		RecordBytes:      foundTbl.RecordCharacter.RecordLength,
		TableFile:        foundFile,
		TableStartRecord: 1,
		TableOffsetBytes: foundTbl.Offset,
		Rows:             foundTbl.Records,
		DataSetID:        lid,
		ProductID:        productID,
		Columns:          cols,
	}, nil
}

func buildDelimitedLabel(tbl *tableDelimited, fileName, lid, productID string) (*odl.Label, error) {
	if len(tbl.RecordDelimited.Fields) == 0 {
		return nil, fmt.Errorf("Table_Delimited defines no Field_Delimited entries")
	}
	delim, err := mapPDS4Delimiter(tbl.FieldDelimiter)
	if err != nil {
		return nil, err
	}

	seenNames := make(map[string]int, len(tbl.RecordDelimited.Fields))
	cols := make([]odl.Column, 0, len(tbl.RecordDelimited.Fields))
	for i, f := range tbl.RecordDelimited.Fields {
		name := strings.TrimSpace(f.Name)
		if name == "" {
			return nil, fmt.Errorf("delimited field %d: missing name", i+1)
		}
		seenNames[name]++
		if seenNames[name] > 1 {
			name = fmt.Sprintf("%s_%d", name, seenNames[name])
		}
		pds3Type, err := mapPDS4Type(f.DataType)
		if err != nil {
			return nil, fmt.Errorf("delimited field %q: %w", name, err)
		}
		num := f.FieldNumber
		if num <= 0 {
			num = i + 1
		}
		cols = append(cols, odl.Column{
			Number:          num,
			Name:            name,
			DataType:        pds3Type,
			Unit:            strings.TrimSpace(f.Unit),
			MissingConstant: strings.TrimSpace(f.SpecialConstants.MissingConstant),
			Description:     strings.Join(strings.Fields(f.Description), " "),
		})
	}

	return &odl.Label{
		Delimiter:        delim,
		TableFile:        fileName,
		TableStartRecord: 1,
		TableOffsetBytes: tbl.Offset,
		Rows:             tbl.Records,
		DataSetID:        lid,
		ProductID:        productID,
		Columns:          cols,
	}, nil
}

func mapPDS4Delimiter(d string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(d)) {
	case "", "comma":
		return ",", nil
	case "horizontal tab", "tab":
		return "\t", nil
	case "semicolon":
		return ";", nil
	case "vertical bar", "pipe":
		return "|", nil
	default:
		return "", fmt.Errorf("unsupported PDS4 field_delimiter %q", d)
	}
}

func mapPDS4Type(pds4Type string) (string, error) {
	t := strings.TrimSpace(pds4Type)
	switch {
	case strings.EqualFold(t, "ASCII_Real"):
		return "ASCII_REAL", nil
	case strings.EqualFold(t, "ASCII_Integer"), strings.EqualFold(t, "ASCII_NonNegative_Integer"):
		return "ASCII_INTEGER", nil
	case strings.EqualFold(t, "ASCII_String"), strings.EqualFold(t, "UTF8_String"), strings.EqualFold(t, "ASCII_Text"):
		return "CHARACTER", nil
	case strings.HasPrefix(strings.ToUpper(t), "ASCII_DATE"):
		return "TIME", nil
	default:
		return "", fmt.Errorf("unsupported PDS4 data_type %q", pds4Type)
	}
}
