package convert

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadRecordsJSONAndJSONL(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	jsonPath := filepath.Join(dir, "data.json")
	jsonBody := `[{"id":1,"name":"a"},{"id":2,"active":true}]`
	if err := os.WriteFile(jsonPath, []byte(jsonBody), 0o644); err != nil {
		t.Fatal(err)
	}
	records, err := ReadRecords(jsonPath, "json")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("expected 2 records, got %d", len(records))
	}

	jsonlPath := filepath.Join(dir, "data.jsonl")
	jsonlBody := "{\"id\":1}\n{\"id\":2,\"name\":\"x\"}\n"
	if err := os.WriteFile(jsonlPath, []byte(jsonlBody), 0o644); err != nil {
		t.Fatal(err)
	}
	records, err = ReadRecords(jsonlPath, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("expected 2 jsonl records, got %d", len(records))
	}
}

func TestReadRecordsFromReaderAuto(t *testing.T) {
	t.Parallel()

	jsonInput := `{"id":1,"name":"a"}`
	records, err := ReadRecordsFromReader(strings.NewReader(jsonInput), "auto")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 record from json input, got %d", len(records))
	}

	jsonlInput := "{\"id\":1}\n{\"id\":2}\n"
	records, err = ReadRecordsFromReader(strings.NewReader(jsonlInput), "auto")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("expected 2 records from jsonl input, got %d", len(records))
	}
}

func TestGenerateCSVFlattensNestedObjects(t *testing.T) {
	t.Parallel()

	records := []map[string]any{
		{"id": 1.0, "meta": map[string]any{"city": "Berlin"}},
		{"id": 2.0, "meta": map[string]any{"city": "Paris"}},
	}
	out, err := GenerateCSV(records)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "id,meta.city") {
		t.Fatalf("expected flattened columns in csv, got:\n%s", out)
	}
	if !strings.Contains(out, "1,Berlin") {
		t.Fatalf("expected first row values, got:\n%s", out)
	}
}

func TestGenerateSQLContainsNullability(t *testing.T) {
	t.Parallel()

	records := []map[string]any{
		{"id": 1.0, "name": "a"},
		{"id": 2.0},
	}
	out, err := GenerateSQL(records, "events", "generic")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "CREATE TABLE events") {
		t.Fatalf("expected create table statement, got:\n%s", out)
	}
	if !strings.Contains(out, "id INTEGER NOT NULL") {
		t.Fatalf("expected required integer id, got:\n%s", out)
	}
	if !strings.Contains(out, "name TEXT NULL") {
		t.Fatalf("expected nullable text name, got:\n%s", out)
	}
}

func TestGenerateSQLPostgresDialect(t *testing.T) {
	t.Parallel()

	records := []map[string]any{
		{"Event Name": "launch", "amount": 1.25},
	}
	out, err := GenerateSQL(records, "Event Log", "postgres")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `CREATE TABLE "event_log"`) {
		t.Fatalf("expected quoted postgres table identifier, got:\n%s", out)
	}
	if !strings.Contains(out, `"event_name" TEXT NOT NULL`) {
		t.Fatalf("expected sanitized and quoted column name, got:\n%s", out)
	}
	if !strings.Contains(out, `"amount" DOUBLE PRECISION NOT NULL`) {
		t.Fatalf("expected numeric type for postgres, got:\n%s", out)
	}
}

func TestGenerateTypeScriptOptionalAndNested(t *testing.T) {
	t.Parallel()

	records := []map[string]any{
		{"id": 1.0, "profile": map[string]any{"city": "Berlin"}},
		{"id": 2.0},
	}
	schema := InferSchema(records)
	out, err := GenerateTypeScript(schema, "event_payload")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "export interface EventPayload") {
		t.Fatalf("expected interface declaration, got:\n%s", out)
	}
	if !strings.Contains(out, "profile?:") {
		t.Fatalf("expected optional nested profile, got:\n%s", out)
	}
	if !strings.Contains(out, "city: string;") {
		t.Fatalf("expected nested city field, got:\n%s", out)
	}
}

func TestGenerateDocsIncludesFields(t *testing.T) {
	t.Parallel()

	records := []map[string]any{
		{"id": 1.0, "active": true},
	}
	schema := InferSchema(records)
	out, err := GenerateDocs(schema, "Events")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "# Events") {
		t.Fatalf("expected docs title, got:\n%s", out)
	}
	if !strings.Contains(out, "| id | number | yes | no | 1 |") {
		t.Fatalf("expected id row in docs, got:\n%s", out)
	}
	if !strings.Contains(out, "| active | boolean | yes | no | true |") {
		t.Fatalf("expected active row in docs, got:\n%s", out)
	}
}
