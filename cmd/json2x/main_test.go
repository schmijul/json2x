package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunReadsFromStdin(t *testing.T) {
	t.Parallel()

	args := []string{"--to", "csv", "--input-format", "jsonl", "-"}
	stdin := strings.NewReader("{\"id\":1,\"name\":\"a\"}\n{\"id\":2,\"name\":\"b\"}\n")
	var out bytes.Buffer
	var errOut bytes.Buffer
	err := run(args, stdin, &out, &errOut)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !strings.Contains(out.String(), "id,name") {
		t.Fatalf("expected csv header, got:\n%s", out.String())
	}
}

func TestRunSQLDialectPostgres(t *testing.T) {
	t.Parallel()

	args := []string{"sql", "--dialect", "postgres", "--input-format", "json", "-"}
	stdin := strings.NewReader(`{"event":"x","amount":1.5}`)
	var out bytes.Buffer
	var errOut bytes.Buffer
	err := run(args, stdin, &out, &errOut)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !strings.Contains(out.String(), `CREATE TABLE "root"`) {
		t.Fatalf("expected postgres-quoted table name, got:\n%s", out.String())
	}
}

func TestRunDialectRejectedForNonSQL(t *testing.T) {
	t.Parallel()

	args := []string{"csv", "--dialect", "postgres", "--input-format", "json", "-"}
	stdin := strings.NewReader(`{"a":1}`)
	var out bytes.Buffer
	var errOut bytes.Buffer
	err := run(args, stdin, &out, &errOut)
	if err == nil {
		t.Fatal("expected error for non-sql dialect usage")
	}
}

func TestRunOutputFlagAfterInput(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	input := filepath.Join(dir, "data.json")
	output := filepath.Join(dir, "data.csv")
	if err := os.WriteFile(input, []byte(`{"id":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"csv", input, "--output", output},
		{"--to", "csv", input, "-o=" + output},
		{"csv", "--output", output, "--", input},
	} {
		var stdout, stderr bytes.Buffer
		if err := run(args, strings.NewReader(""), &stdout, &stderr); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		if stdout.Len() != 0 {
			t.Fatalf("%v: unexpected stdout: %q", args, stdout.String())
		}
		got, err := os.ReadFile(output)
		if err != nil || string(got) != "id\n1\n" {
			t.Fatalf("%v: output = %q, err = %v", args, got, err)
		}
		if err := os.Remove(output); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRunRejectsTrailingUnknownFlag(t *testing.T) {
	t.Parallel()
	var out, errOut bytes.Buffer
	err := run([]string{"csv", "-", "--unknown"}, strings.NewReader(`{"id":1}`), &out, &errOut)
	if err == nil || !strings.Contains(err.Error(), "flag provided but not defined") {
		t.Fatalf("expected unknown-flag error, got %v", err)
	}
}
