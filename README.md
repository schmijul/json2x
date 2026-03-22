# json2x

`json2x` is a Go CLI that converts JSON into:

- CSV
- SQL schema DDL
- TypeScript types
- Markdown docs

It supports standard JSON files (`.json`) and JSONL files (`.jsonl`).

## Build

```bash
go build -o json2x ./cmd/json2x
```

## Usage

Subcommand style:

```bash
./json2x csv data.json
./json2x sql data.jsonl --name events
./json2x ts data.json --name Payload
./json2x docs data.json --output schema.md
```

`--to` shortcut style:

```bash
./json2x --to csv data.json
```

`stdin` / pipes:

```bash
cat data.jsonl | ./json2x csv --input-format jsonl -
cat data.json | ./json2x --to ts --input-format json -
```

SQL dialect:

```bash
./json2x sql data.json --dialect generic
./json2x sql data.json --dialect postgres
```

Common flags:

- `--input-format auto|json|jsonl`
- `--name <name>`
- `--output <path>` (or `-o`)
- `--dialect generic|postgres` (SQL only)

## Save output to a file

Use `--output` (or `-o`) to write generated content to disk.

```bash
./json2x csv data.json --output data.csv
./json2x sql data.json --output schema.sql
./json2x ts data.json --output types.ts
./json2x docs data.json --output docs.md
```

Without `--output`, `json2x` prints to stdout.

## Release

Push a tag like `v0.1.0` to trigger the GitHub Actions workflow in `.github/workflows/release.yml`.
It builds binaries for Linux/macOS/Windows and attaches them to the GitHub release.
