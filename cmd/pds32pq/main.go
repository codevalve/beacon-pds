package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/codevalve/beacon-pds/internal/odl"
	"github.com/codevalve/beacon-pds/internal/parquetwriter"
	"github.com/codevalve/beacon-pds/internal/provenance"
	"github.com/codevalve/beacon-pds/internal/reader"
)

// version is overridden at release build time via -ldflags "-X main.version=...".
var version = "0.2.0-dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		printUsage()
		return fmt.Errorf("missing subcommand")
	}

	switch args[0] {
	case "inspect":
		return runInspect(args[1:])
	case "convert":
		return runConvert(args[1:])
	case "version", "-v", "--version":
		fmt.Printf("pds32pq %s\n", version)
		return nil
	case "-h", "--help", "help":
		printUsage()
		return nil
	default:
		printUsage()
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `pds32pq - Convert NASA PDS3 fixed-width ASCII tables to Apache Parquet

Usage:
  pds32pq inspect <input.lbl>
  pds32pq convert <input.lbl> <output.parquet> [--data path/to/file.tab] [--sidecar] [--rejects path/to/rejects.jsonl] [--source-url url] [--max-rows N]
  pds32pq version
`)
}

func runInspect(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: pds32pq inspect <input.lbl>")
	}
	lbl, err := odl.ParseFile(args[0])
	if err != nil {
		return err
	}

	fmt.Printf("Label:        %s\n", args[0])
	if lbl.DataSetID != "" {
		fmt.Printf("DataSetID:    %s\n", lbl.DataSetID)
	}
	if lbl.ProductID != "" {
		fmt.Printf("ProductID:    %s\n", lbl.ProductID)
	}
	if lbl.CoordinateSystem != "" {
		fmt.Printf("CoordSystem:  %s\n", lbl.CoordinateSystem)
	}
	if lbl.TableFile != "" {
		fmt.Printf("TableFile:    %s\n", lbl.TableFile)
	}
	fmt.Printf("RecordBytes:  %d\n", lbl.RecordBytes)
	if lbl.Rows > 0 {
		fmt.Printf("DeclaredRows: %d\n", lbl.Rows)
	}
	fmt.Printf("Columns:      %d\n\n", len(lbl.Columns))

	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "#\tNAME\tPDS_TYPE\tPARQUET_TYPE\tSTART\tBYTES\tUNIT\tMISSING")
	for i, c := range lbl.Columns {
		pqType, err := parquetwriter.ParquetTypeName(c.DataType)
		if err != nil {
			pqType = "UNSUPPORTED"
		}
		num := c.Number
		if num == 0 {
			num = i + 1
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%d\t%d\t%s\t%s\n",
			num, c.Name, c.DataType, pqType, c.StartByte, c.Bytes, c.Unit, c.MissingConstant)
	}
	return tw.Flush()
}

func runConvert(args []string) error {
	fs := flag.NewFlagSet("convert", flag.ContinueOnError)
	dataPath := fs.String("data", "", "path to fixed-width ASCII data file (defaults to ^TABLE relative to label)")
	sidecar := fs.Bool("sidecar", true, "write <dataset>.metadata.json and SHA256SUMS")
	rejectsPath := fs.String("rejects", "", "optional JSONL path for rejected rows (without this, any bad row fails)")
	sourceURL := fs.String("source-url", "", "optional NASA PDS source URL for provenance metadata")
	maxRows := fs.Int("max-rows", 0, "optional maximum number of rows to convert (0 = all)")

	// Allow flags before or after positional arguments.
	flagArgs, posArgs := splitFlagsAndPositionals(args, map[string]bool{
		"data":       true,
		"rejects":    true,
		"source-url": true,
		"max-rows":   true,
	})
	if err := fs.Parse(flagArgs); err != nil {
		return err
	}
	if len(posArgs) != 2 {
		return fmt.Errorf("usage: pds32pq convert <input.lbl> <output.parquet> [--data file.tab] [--sidecar] [--rejects rejects.jsonl] [--source-url url]")
	}

	labelPath := posArgs[0]
	outputPath := posArgs[1]

	lbl, err := odl.ParseFile(labelPath)
	if err != nil {
		return err
	}

	resolvedDataPath := *dataPath
	if resolvedDataPath == "" {
		if lbl.TableFile == "" {
			return fmt.Errorf("label has no ^TABLE pointer and --data was not provided")
		}
		resolvedDataPath = filepath.Join(filepath.Dir(labelPath), lbl.TableFile)
	}

	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	inFile, err := os.Open(resolvedDataPath)
	if err != nil {
		return fmt.Errorf("open data file %q: %w", resolvedDataPath, err)
	}
	defer inFile.Close()

	outFile, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("create output file %q: %w", outputPath, err)
	}
	defer outFile.Close()

	pw, err := parquetwriter.New(outFile, lbl)
	if err != nil {
		return err
	}

	opts := reader.Options{
		MaxRows: *maxRows,
	}
	var rejectFile *os.File
	if *rejectsPath != "" {
		rejectFile, err = os.Create(*rejectsPath)
		if err != nil {
			return fmt.Errorf("create rejects file %q: %w", *rejectsPath, err)
		}
		defer rejectFile.Close()

		enc := json.NewEncoder(rejectFile)
		opts.OnReject = func(re reader.RowError) error {
			return enc.Encode(re)
		}
	}

	stats, streamErr := reader.Stream(inFile, lbl, opts, pw.WriteRow)
	if closeErr := pw.Close(); closeErr != nil && streamErr == nil {
		streamErr = closeErr
	}
	if streamErr != nil {
		_ = os.Remove(outputPath)
		return streamErr
	}

	if err := outFile.Sync(); err != nil {
		return fmt.Errorf("sync output file: %w", err)
	}

	if lbl.Rows > 0 && *maxRows == 0 && stats.TotalRows != lbl.Rows {
		fmt.Fprintf(os.Stderr, "warning: read %d rows, but label declares ROWS=%d\n", stats.TotalRows, lbl.Rows)
	}

	fmt.Printf("Converted %d/%d rows (%d rejected) -> %s\n",
		stats.AcceptedRows, stats.TotalRows, stats.RejectedRows, outputPath)

	if *sidecar {
		meta, err := provenance.BuildMetadata(lbl, labelPath, resolvedDataPath, outputPath, *sourceURL, stats)
		if err != nil {
			return err
		}
		scPath, err := provenance.WriteSidecar(outputPath, meta)
		if err != nil {
			return err
		}
		manifestPath, err := provenance.WriteSHA256SUMS(filepath.Dir(outputPath), []string{
			labelPath,
			resolvedDataPath,
			outputPath,
			scPath,
		})
		if err != nil {
			return err
		}
		fmt.Printf("Sidecar:   %s\nChecksums: %s\n", scPath, manifestPath)
	}

	return nil
}

// splitFlagsAndPositionals separates flags (with optional =value or next-arg value)
// from positional arguments so users can pass flags before or after <input.lbl> <output.parquet>.
func splitFlagsAndPositionals(args []string, valueFlags map[string]bool) (flagArgs, posArgs []string) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			posArgs = append(posArgs, arg)
			continue
		}
		flagArgs = append(flagArgs, arg)
		name := strings.TrimLeft(arg, "-")
		if eq := strings.IndexByte(name, '='); eq >= 0 {
			continue
		}
		if valueFlags[name] && i+1 < len(args) {
			i++
			flagArgs = append(flagArgs, args[i])
		}
	}
	return flagArgs, posArgs
}
