package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"json2x/internal/convert"
)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout io.Writer, stderr io.Writer) error {
	subcommand := ""
	if len(args) > 0 && isTarget(args[0]) {
		subcommand = args[0]
		args = args[1:]
	}

	fs := flag.NewFlagSet("json2x", flag.ContinueOnError)
	fs.SetOutput(stderr)
	to := fs.String("to", "", "output target: csv|sql|ts|docs")
	output := fs.String("output", "", "write output to a file path")
	shortOutput := fs.String("o", "", "alias for --output")
	name := fs.String("name", "", "type/table/docs name")
	inputFormat := fs.String("input-format", "auto", "input format: auto|json|jsonl")
	dialect := fs.String("dialect", "generic", "sql dialect: generic|postgres")

	flagArgs, rest := splitArgs(fs, args)
	if err := fs.Parse(flagArgs); err != nil {
		return err
	}
	if len(rest) > 1 {
		return fmt.Errorf("expected at most one input file")
	}

	target := subcommand
	if *to != "" {
		if target != "" && target != *to {
			return fmt.Errorf("conflicting targets: subcommand %q and --to %q", target, *to)
		}
		target = *to
	}
	if !isTarget(target) {
		return fmt.Errorf("missing target; use subcommand (csv|sql|ts|docs) or --to")
	}
	if target != "sql" && strings.TrimSpace(*dialect) != "" && strings.ToLower(strings.TrimSpace(*dialect)) != "generic" {
		return fmt.Errorf("--dialect is only supported for sql target")
	}

	if *shortOutput != "" {
		*output = *shortOutput
	}

	inputPath := "-"
	if len(rest) >= 1 {
		inputPath = rest[0]
	}

	var (
		records []map[string]any
		err     error
	)
	if inputPath == "-" {
		records, err = convert.ReadRecordsFromReader(stdin, *inputFormat)
	} else {
		records, err = convert.ReadRecords(inputPath, *inputFormat)
	}
	if err != nil {
		return err
	}
	if len(records) == 0 {
		return fmt.Errorf("no records loaded from input")
	}

	schema := convert.InferSchema(records)
	targetName := resolveName(*name, inputPath, target)

	var result string
	switch target {
	case "csv":
		result, err = convert.GenerateCSV(records)
	case "sql":
		result, err = convert.GenerateSQL(records, targetName, *dialect)
	case "ts":
		result, err = convert.GenerateTypeScript(schema, targetName)
	case "docs":
		result, err = convert.GenerateDocs(schema, targetName)
	default:
		return fmt.Errorf("unsupported target %q", target)
	}
	if err != nil {
		return err
	}

	if *output != "" {
		return os.WriteFile(*output, []byte(result), 0o644)
	}
	_, err = io.WriteString(stdout, result)
	return err
}

// Keep flags after the input path valid without changing Go's flag syntax.
func splitArgs(fs *flag.FlagSet, args []string) (flags, positional []string) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return flags, append(positional, args[i+1:]...)
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			positional = append(positional, arg)
			continue
		}
		flags = append(flags, arg)
		name, _, inlined := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-"), "=")
		if f := fs.Lookup(name); f != nil && !inlined && i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	return flags, positional
}

func isTarget(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "csv", "sql", "ts", "docs":
		return true
	default:
		return false
	}
}

func resolveName(explicit string, inputPath string, target string) string {
	if strings.TrimSpace(explicit) != "" {
		return explicit
	}
	base := strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath))
	if base == "" || base == "." || base == string(filepath.Separator) || base == "-" {
		base = "root"
	}
	if target == "ts" {
		return base
	}
	return strings.ToLower(base)
}
