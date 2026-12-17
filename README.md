<p align="center">
  <img src="docs/beacon-pds-logo.svg" width="240" alt="beacon-pds logo" />
</p>

# beacon-pds

> **Status: Active Prototype (`v0.2`)** — Built for planetary scientists and heliophysics researchers. Feedback, edge-case `.LBL` files, and dataset requests are welcome!

**`beacon-pds`** is a pure-Go toolkit for unlocking legacy and modern NASA Planetary Data System (**PDS3** & **PDS4**) observations into modern, columnar **Apache Parquet**—with zero Python/conda dependencies, strict fixed-width validation, normalized `null` sentinels, and cryptographic provenance.

Its CLI tools—**`pds32pq`** (PDS3 ODL `.LBL` + ASCII `.TAB`) and **`pds42pq`** (PDS4 XML + `Table_Character`)—convert archival tables into single-file, DuckDB-ready `.parquet` datasets in milliseconds.

## Supported Missions

<table>
  <tr>
    <td align="center" valign="top" width="170">
      <img src="docs/badges/pioneer-10.svg" width="112" height="112" alt="Pioneer 10 Supported" /><br />
      <strong>Pioneer 10</strong><br />
      <sub>HVM Magnetometer (PDS3)</sub>
    </td>
    <td align="center" valign="top" width="170">
      <img src="docs/badges/pioneer-11.svg" width="112" height="112" alt="Pioneer 11 Supported" /><br />
      <strong>Pioneer 11</strong><br />
      <sub>HVM Magnetometer (PDS3)</sub>
    </td>
    <td align="center" valign="top" width="170">
      <img src="docs/badges/voyager.svg" width="112" height="112" alt="Voyager Supported" /><br />
      <strong>Voyager 1 &amp; 2</strong><br />
      <sub>Cruise Magnetometer (PDS3)</sub>
    </td>
    <td align="center" valign="top" width="170">
      <img src="docs/badges/cassini.svg" width="112" height="112" alt="Cassini Supported" /><br />
      <strong>Cassini</strong><br />
      <sub>FGM Magnetometer (PDS3)</sub>
    </td>
  </tr>
  <tr>
    <td align="center" valign="top" width="170">
      <img src="docs/badges/galileo.svg" width="112" height="112" alt="Galileo Supported" /><br />
      <strong>Galileo</strong><br />
      <sub>MAG Asteroid Flyby (PDS3)</sub>
    </td>
    <td align="center" valign="top" width="170">
      <img src="docs/badges/messenger.svg" width="112" height="112" alt="MESSENGER Supported" /><br />
      <strong>MESSENGER</strong><br />
      <sub>Mercury MSO MAG (PDS3)</sub>
    </td>
    <td align="center" valign="top" width="170">
      <img src="docs/badges/maven.svg" width="112" height="112" alt="MAVEN Supported" /><br />
      <strong>MAVEN</strong><br />
      <sub>Mars MAG 1s (PDS4 XML)</sub>
    </td>
    <td align="center" valign="top" width="170">
      <img src="docs/badges/juno.svg" width="112" height="112" alt="Juno Supported" /><br />
      <strong>Juno</strong><br />
      <sub>Waves Io e-Dens (PDS4 CSV)</sub>
    </td>
  </tr>
</table>

---

## Why `beacon-pds`?

Decades of outer-planet and heliophysics observations (Pioneer 10/11, Voyager, and more) live in fixed-width ASCII tables paired with legacy ODL `.LBL` headers. Working with them today usually means:
* Wrestling with fragile ad-hoc scripts or heavy Python/conda environments.
* Silently mis-slicing columns when record widths drift.
* Remembering to filter out magic sentinel values (`999.99`, `-9999.99`, `-99`) before running statistics.
* Losing units, coordinate frames, and column descriptions once data leaves its `.LBL` file.

`pds32pq` solves this in a **single static `CGO_ENABLED=0` binary**:
* **Strict by default:** Every row is checked against `RECORD_BYTES` and column types. Bad rows fail loudly—or log to a structured `--rejects` JSONL file.
* **Nulls done right:** Documented `MISSING_CONSTANT` sentinels become true Parquet `null` values.
* **Column order & UTC timestamps:** Preserves `.LBL` `COLUMN_NUMBER` order and parses ISO-8601 and PDS3 `YYYY-DOY` timestamps into UTC `TIMESTAMP_MILLIS`.
* **Provenance included:** Generates a companion `<dataset>.metadata.json` sidecar (preserving units, coordinate systems, descriptions, and source URLs) and a `SHA256SUMS` manifest.

---

## Quick Start

### Option A: Download Pre-built Binaries (Recommended)
Static, zero-dependency binaries (`macOS`, `Linux`, `Windows`) are published on the [GitHub Releases](https://github.com/codevalve/beacon-pds/releases) page with `SHA256SUMS` verification.

### Option B: Build from Source
Requires Go 1.23+ (`CGO_ENABLED=0` supported for macOS, Linux, and Windows):

```bash
CGO_ENABLED=0 go build -o pds32pq ./cmd/pds32pq
CGO_ENABLED=0 go build -o pds42pq ./cmd/pds42pq
```

### 1. Inspect a PDS3 Label
Preview the parsed schema, byte offsets, units, and sentinel values before converting:

```bash
./pds32pq inspect fixtures/p10_real/P10_HVM_JUP_NEAR_ENC_1MIN.LBL
```

```text
Label:        fixtures/p10_real/P10_HVM_JUP_NEAR_ENC_1MIN.LBL
DataSetID:    P10-J-HVM-4-SUMM-NEAR-ENC-1MIN-V1.0
ProductID:    P10_HVM_JUP_NEAR_ENC_1MIN
TableFile:    P10_HVM_JUP_NEAR_ENC_1MIN.TAB
RecordBytes:  98
DeclaredRows: 413
Columns:      7

#  NAME  PDS_TYPE    PARQUET_TYPE            START  BYTES  UNIT    MISSING
1  TIME  TIME        TIMESTAMP_MILLIS (UTC)  1      24     N/A     
2  R     ASCII_REAL  DOUBLE                  25     12     RADII   
3  LAT   ASCII_REAL  DOUBLE                  37     12     DEGREE  
4  LON   ASCII_REAL  DOUBLE                  49     12     DEGREE  
5  BX    ASCII_REAL  DOUBLE                  61     12     GAMMA   
6  BY    ASCII_REAL  DOUBLE                  73     12     GAMMA   
7  BZ    ASCII_REAL  DOUBLE                  85     12     GAMMA   
```

### 2. Convert to Apache Parquet
Convert the full table—or use `--max-rows` to test a small window first:

```bash
./pds32pq convert \
  fixtures/p10_real/P10_HVM_JUP_NEAR_ENC_1MIN.LBL \
  p10_hvm.parquet \
  --source-url https://pds-ppi.igpp.ucla.edu/data/P10-J-HVM-4-SUMM-NEAR-ENC-1MIN-V1.0/DATA/
```

This emits:
* `p10_hvm.parquet`
* `p10_hvm.metadata.json`
* `SHA256SUMS`

### 3. Query Directly in DuckDB
A converted Pioneer 10 Jupiter near-encounter dataset is already included in `fixtures/p10_real/`:

```sql
SELECT TIME, R, LAT, LON, BX, BY, BZ
FROM 'fixtures/p10_real/p10_hvm_jup_near_enc_1min.parquet'
LIMIT 5;
```

### 4. Convert PDS4 XML Datasets (`pds42pq`)
`pds42pq` supports both fixed-width **`Table_Character`** (e.g., MAVEN) and delimited **`Table_Delimited`** CSV/TSV/semicolon tables (e.g., Juno):

```bash
# Inspect and convert a PDS4 Table_Character dataset (MAVEN Mars MAG)
./pds42pq inspect fixtures/pds4_real/mvn_mag_l2_2014283ss1s_20141010_v01_r01.xml
./pds42pq convert fixtures/pds4_real/mvn_mag_l2_2014283ss1s_20141010_v01_r01.xml mvn_mag.parquet

# Inspect and convert a PDS4 Table_Delimited dataset (Juno Io Electron Density)
./pds42pq inspect fixtures/pds4_delim_real/wav_2023-364T00-00-00_e-dens-i_v1.0.lblx
./pds42pq convert fixtures/pds4_delim_real/wav_2023-364T00-00-00_e-dens-i_v1.0.lblx juno_io.parquet
```

---

## CLI Reference

```text
pds32pq inspect <input.lbl>
pds32pq convert <input.lbl> <output.parquet> [flags]
```

| Flag | Default | Description |
| :--- | :--- | :--- |
| `--data` | `^TABLE` from `.LBL` | Path to fixed-width ASCII data file |
| `--sidecar` | `true` | Write `<dataset>.metadata.json` and `SHA256SUMS` |
| `--rejects` | `""` | Write rejected rows to a JSONL file instead of aborting on first error |
| `--max-rows` | `0` (all) | Convert at most `N` rows (useful for sampling large archives) |
| `--source-url` | `""` | Original NASA PDS URL recorded in `<dataset>.metadata.json` |

---

## Supported PDS3 Type Mapping

| PDS3 `DATA_TYPE` | Parquet Type | Notes |
| :--- | :--- | :--- |
| `ASCII_INTEGER` | `INT64` | Optional; `MISSING_CONSTANT` → `null` |
| `ASCII_REAL` | `DOUBLE` | Optional; `MISSING_CONSTANT` → `null` |
| `CHARACTER` | `UTF8` (`BYTE_ARRAY`) | Trimmed; `MISSING_CONSTANT` → `null` |
| `TIME`, `DATE` | `TIMESTAMP_MILLIS` (UTC) | Supports ISO-8601 and PDS3 `YYYY-DOY` |

Also supports `^TABLE` / `^ASCII_TABLE` record-offset tuples (e.g., `("FILE.TAB", 12)`), nested `OBJECT` blocks inside `COLUMN`, and multi-item vector columns (`ITEMS` / `ITEM_BYTES`).

---

## Repository Layout

`beacon-pds` is structured as a multi-CLI Go module so future PDS tools (such as PDS4 XML converters) can share the same core packages:

* `cmd/pds32pq` — CLI entrypoint for PDS3 ASCII tables → Parquet
* `cmd/pds42pq` — CLI entrypoint for PDS4 XML (`Table_Character` & `Table_Delimited`) → Parquet
* `internal/odl` — Zero-dependency pure-Go ODL `.LBL` lexer/parser
* `internal/pds4` — Pure-Go `encoding/xml` PDS4 label parser
* `internal/reader` — Streaming fixed-width ASCII reader with strict `RECORD_BYTES` checks
* `internal/parquetwriter` — Dynamic `parquet-go` schema builder and sentinel normalizer
* `internal/provenance` — Metadata sidecar & `SHA256SUMS` generator
* `fixtures/` — Sample and pilot Pioneer 10 magnetometer datasets

---

## Contributing & Workflow

This repository follows **GitFlow**:
* `master` — release-ready snapshots
* `develop` — active integration branch
* `feature/<name>` — new features and dataset support branched from `develop`

Run the full test suite before opening a PR:

```bash
go test -v ./...
```
