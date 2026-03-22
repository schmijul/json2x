package main

import (
	"bytes"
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
