# PRD: beacon-pds (pds32pq) — v0.2

## Problem Statement
Decades of valuable NASA Planetary Data System (PDS3) outer-planet and heliophysics observations remain locked in fixed-width ASCII `.TAB`/`.TXT` files paired with legacy ODL `.LBL` headers. Existing readers either require heavy Python/conda stacks, omit strict validation, or leave sentinel values (`999.99`, `-9999`) unnormalized.

## Goal & Success Criteria (v0.1 Release)
Build a single static, zero-CGO Go CLI binary (`pds32pq`) that converts legacy PDS3 ASCII table + label pairs into clean, typed Apache Parquet files ready for direct querying in DuckDB, plus ship one fully converted, provenance-verified public dataset.
* **Single static binary:** Cross-compiles cleanly with `CGO_ENABLED=0` for macOS, Linux, and Windows—zero runtime dependencies for end users.
* **No silent parsing errors:** Every row matches the `.LBL` `RECORD_BYTES` width spec; out-of-range or unparseable fields fail loudly or log to a structured reject file.
* **Traceable provenance:** Every generated `.parquet` file includes a companion `<dataset>.metadata.json` sidecar and `SHA256SUMS` manifest pointing back to the original NASA source URLs.
* **Direct DuckDB queryability:** Output loads cleanly with `SELECT * FROM 'output.parquet' LIMIT 10;`.

## Target Pilot Dataset
* **Primary target:** One Pioneer 10 or 11 Magnetometer (or Voyager Cruise) hourly-average ASCII table (`.LBL` + `.TAB`/`.TXT`).

## Tech Stack (Locked)
* **Language:** Go (1.23+, pure Go, `CGO_ENABLED=0`)
* **Parquet Engine:** `github.com/parquet-go/parquet-go` (dynamic schema via `parquet.NewSchema` / `parquet.RowBuilder`)
* **ODL `.LBL` Parser:** Hand-rolled pure-Go lexer/parser in `internal/odl` (~150 lines, zero external deps)
* **CLI Framework:** Standard library `flag` package (switch to `cobra` only if subcommands outgrow a clean `switch os.Args[1]`)

## Core Requirements (In Scope)
1. **ODL/Label Parser (`internal/odl`):** Extract `RECORD_BYTES`, `START_BYTE`, `BYTES`, `DATA_TYPE`, `NAME`, `UNIT`, `MISSING_CONSTANT`, and `DESCRIPTION` from `OBJECT = COLUMN ... END_OBJECT = COLUMN` blocks.
2. **Fixed-Width Streaming Reader (`internal/reader`):** Stream ASCII rows via `bufio.Reader` / `[]byte` slicing using exact 1-indexed `START_BYTE` and `BYTES` offsets without loading entire archives into memory.
3. **Type & Sentinel Normalization (`internal/parquetwriter`):** Map PDS3 types (`ASCII_INTEGER`, `ASCII_REAL`, `CHARACTER`, `TIME`/`DATE`) to Parquet types (`INT64`, `DOUBLE`, `BYTE_ARRAY`/`UTF8`, `INT64` UTC timestamp where verified). Map documented `MISSING_CONSTANT` values to proper Parquet `null`.
4. **Provenance Sidecar & Hashing (`internal/provenance`):** Emit `<dataset>.metadata.json` (preserving original units, coordinate frames, and column descriptions) and `SHA256SUMS` for source and output files.
5. **CLI Commands (`cmd/pds32pq`):**
   * `pds32pq convert <input.lbl> <output.parquet> [--data path/to/file.tab] [--sidecar]`
   * `pds32pq inspect <input.lbl>` (prints parsed schema, byte offsets, and sentinel values without converting)

## Out of Scope (v0.1)
* CGO dependencies (no embedded DuckDB C library inside the binary).
* Binary PDS3 tables, FITS images, or SPICE kernels.
* PDS4 XML labels (candidate for v0.2).
* Automatic scraping/mirroring of entire NASA PDS nodes.
