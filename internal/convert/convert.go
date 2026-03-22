package convert

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

type ValueType string

const (
	TypeNull    ValueType = "null"
	TypeBool    ValueType = "boolean"
	TypeInt     ValueType = "integer"
	TypeNumber  ValueType = "number"
	TypeString  ValueType = "string"
	TypeObject  ValueType = "object"
	TypeArray   ValueType = "array"
	defaultName           = "Root"
)

type SchemaField struct {
	Present int
	Node    *SchemaNode
}

type SchemaNode struct {
	Types       map[ValueType]bool
	Example     any
	ObjectCount int
	Fields      map[string]*SchemaField
	Elem        *SchemaNode
}

type FlatFieldStat struct {
	Present int
	Types   map[ValueType]bool
}

func ReadRecords(path string, inputFormat string) ([]map[string]any, error) {
	format := strings.ToLower(strings.TrimSpace(inputFormat))
	if format == "auto" || format == "" {
		if strings.HasSuffix(strings.ToLower(path), ".jsonl") {
			format = "jsonl"
		} else {
			format = "json"
		}
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	switch format {
	case "json":
		return decodeJSON(file)
	case "jsonl":
		return decodeJSONL(file)
	default:
		return nil, fmt.Errorf("unsupported input format %q (expected auto|json|jsonl)", inputFormat)
	}
}

func ReadRecordsFromReader(r io.Reader, inputFormat string) ([]map[string]any, error) {
	format := strings.ToLower(strings.TrimSpace(inputFormat))
	switch format {
	case "", "auto":
		data, err := io.ReadAll(r)
		if err != nil {
			return nil, err
		}
		records, err := decodeJSON(bytes.NewReader(data))
		if err == nil {
			return records, nil
		}
		records, err = decodeJSONL(bytes.NewReader(data))
		if err == nil {
			return records, nil
		}
		return nil, fmt.Errorf("auto-detect failed: input is neither valid JSON object/array nor JSONL object records")
	case "json":
		return decodeJSON(r)
	case "jsonl":
		return decodeJSONL(r)
	default:
		return nil, fmt.Errorf("unsupported input format %q (expected auto|json|jsonl)", inputFormat)
	}
}

func InferSchema(records []map[string]any) *SchemaNode {
	root := newSchemaNode()
	for _, rec := range records {
		root.AddValue(rec)
	}
	return root
}

func InferFlatStats(records []map[string]any) map[string]*FlatFieldStat {
	stats := map[string]*FlatFieldStat{}
	for _, rec := range records {
		seen := map[string]bool{}
		collectFlatStats("", rec, stats, seen)
	}
	return stats
}

func GenerateCSV(records []map[string]any) (string, error) {
	if len(records) == 0 {
		return "", fmt.Errorf("cannot generate CSV from empty input")
	}

	flatRows := make([]map[string]string, 0, len(records))
	columnsSet := map[string]bool{}
	for _, rec := range records {
		flat := map[string]string{}
		flattenForCSV("", rec, flat)
		flatRows = append(flatRows, flat)
		for col := range flat {
			columnsSet[col] = true
		}
	}

	cols := sortedKeys(columnsSet)
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write(cols); err != nil {
		return "", err
	}
	for _, row := range flatRows {
		record := make([]string, len(cols))
		for i, col := range cols {
			record[i] = row[col]
		}
		if err := w.Write(record); err != nil {
			return "", err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func GenerateSQL(records []map[string]any, tableName string, dialect string) (string, error) {
	if len(records) == 0 {
		return "", fmt.Errorf("cannot generate SQL from empty input")
	}
	if strings.TrimSpace(tableName) == "" {
		tableName = "records"
	}
	dialect = strings.ToLower(strings.TrimSpace(dialect))
	if dialect == "" {
		dialect = "generic"
	}
	if dialect != "generic" && dialect != "postgres" {
		return "", fmt.Errorf("unsupported sql dialect %q (expected generic|postgres)", dialect)
	}

	stats := InferFlatStats(records)
	if len(stats) == 0 {
		return "", fmt.Errorf("no columns inferred from input")
	}

	paths := make([]string, 0, len(stats))
	for path := range stats {
		paths = append(paths, path)
	}
	sort.Strings(paths)

	lines := make([]string, 0, len(paths))
	for _, path := range paths {
		stat := stats[path]
		colName := formatIdentifier(strings.ReplaceAll(path, ".", "_"), dialect)
		colType := sqlType(stat.Types)
		nullability := "NULL"
		if stat.Present == len(records) && !stat.Types[TypeNull] {
			nullability = "NOT NULL"
		}
		lines = append(lines, fmt.Sprintf("  %s %s %s", colName, colType, nullability))
	}

	var b strings.Builder
	b.WriteString("CREATE TABLE ")
	b.WriteString(formatIdentifier(tableName, dialect))
	b.WriteString(" (\n")
	b.WriteString(strings.Join(lines, ",\n"))
	b.WriteString("\n);\n")
	return b.String(), nil
}

func GenerateTypeScript(root *SchemaNode, typeName string) (string, error) {
	if root == nil {
		return "", fmt.Errorf("schema is nil")
	}
	if strings.TrimSpace(typeName) == "" {
		typeName = defaultName
	}
	typeName = toPascalCase(typeName)

	typ := renderTypeScriptType(root, 0)
	if root.Types[TypeObject] && len(nonNullKinds(root)) == 1 {
		return fmt.Sprintf("export interface %s %s\n", typeName, typ), nil
	}
	return fmt.Sprintf("export type %s = %s;\n", typeName, typ), nil
}

func GenerateDocs(root *SchemaNode, title string) (string, error) {
	if root == nil {
		return "", fmt.Errorf("schema is nil")
	}
	if strings.TrimSpace(title) == "" {
		title = defaultName
	}

	rows := make([]docRow, 0)
	if root.Types[TypeObject] {
		keys := make([]string, 0, len(root.Fields))
		for k := range root.Fields {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			field := root.Fields[k]
			required := field.Present == root.ObjectCount
			walkDocRows(field.Node, k, required, &rows)
		}
	}

	var b strings.Builder
	b.WriteString("# ")
	b.WriteString(title)
	b.WriteString("\n\n")
	b.WriteString("| Field | Type | Required | Nullable | Example |\n")
	b.WriteString("| --- | --- | --- | --- | --- |\n")
	for _, row := range rows {
		b.WriteString(fmt.Sprintf("| %s | %s | %s | %s | %s |\n", row.Field, row.Type, yesNo(row.Required), yesNo(row.Nullable), row.Example))
	}
	return b.String(), nil
}

func decodeJSON(r io.Reader) ([]map[string]any, error) {
	dec := json.NewDecoder(r)
	dec.UseNumber()

	var top any
	if err := dec.Decode(&top); err != nil {
		return nil, err
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("json input must contain exactly one top-level value")
		}
		return nil, err
	}

	switch v := top.(type) {
	case map[string]any:
		return []map[string]any{v}, nil
	case []any:
		records := make([]map[string]any, 0, len(v))
		for i, item := range v {
			obj, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("array element %d is not an object", i)
			}
			records = append(records, obj)
		}
		return records, nil
	default:
		return nil, fmt.Errorf("top-level JSON must be an object or an array of objects")
	}
}

func decodeJSONL(r io.Reader) ([]map[string]any, error) {
	scanner := bufio.NewScanner(r)
	// Allow large JSON lines up to 10MB.
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)

	records := make([]map[string]any, 0)
	line := 0
	for scanner.Scan() {
		line++
		text := strings.TrimSpace(scanner.Text())
		if text == "" {
			continue
		}
		dec := json.NewDecoder(strings.NewReader(text))
		dec.UseNumber()

		var item any
		if err := dec.Decode(&item); err != nil {
			return nil, fmt.Errorf("jsonl line %d: %w", line, err)
		}
		obj, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("jsonl line %d is not an object", line)
		}
		records = append(records, obj)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("no JSON records found in input")
	}
	return records, nil
}

func newSchemaNode() *SchemaNode {
	return &SchemaNode{
		Types:  map[ValueType]bool{},
		Fields: map[string]*SchemaField{},
	}
}

func (n *SchemaNode) AddValue(v any) {
	if n == nil {
		return
	}
	if n.Example == nil && v != nil {
		n.Example = v
	}

	switch val := v.(type) {
	case nil:
		n.Types[TypeNull] = true
	case bool:
		n.Types[TypeBool] = true
	case string:
		n.Types[TypeString] = true
	case json.Number:
		if isInteger(val.String()) {
			n.Types[TypeInt] = true
		} else {
			n.Types[TypeNumber] = true
		}
	case float64:
		if float64(int64(val)) == val {
			n.Types[TypeInt] = true
		} else {
			n.Types[TypeNumber] = true
		}
	case map[string]any:
		n.Types[TypeObject] = true
		n.ObjectCount++
		for k, childValue := range val {
			field := n.Fields[k]
			if field == nil {
				field = &SchemaField{Node: newSchemaNode()}
				n.Fields[k] = field
			}
			field.Present++
			field.Node.AddValue(childValue)
		}
	case []any:
		n.Types[TypeArray] = true
		if n.Elem == nil {
			n.Elem = newSchemaNode()
		}
		for _, item := range val {
			n.Elem.AddValue(item)
		}
	default:
		n.Types[valueType(val)] = true
	}
}

func collectFlatStats(prefix string, value any, stats map[string]*FlatFieldStat, seen map[string]bool) {
	switch v := value.(type) {
	case map[string]any:
		for k, child := range v {
			path := joinPath(prefix, k)
			collectFlatStats(path, child, stats, seen)
		}
	case []any:
		addFlatStat(prefix, valueType(v), stats, seen)
	case nil:
		addFlatStat(prefix, TypeNull, stats, seen)
	default:
		addFlatStat(prefix, valueType(v), stats, seen)
	}
}

func addFlatStat(path string, typ ValueType, stats map[string]*FlatFieldStat, seen map[string]bool) {
	if path == "" {
		return
	}
	stat := stats[path]
	if stat == nil {
		stat = &FlatFieldStat{Types: map[ValueType]bool{}}
		stats[path] = stat
	}
	if !seen[path] {
		stat.Present++
		seen[path] = true
	}
	stat.Types[typ] = true
}

func flattenForCSV(prefix string, value any, out map[string]string) {
	switch v := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			flattenForCSV(joinPath(prefix, k), v[k], out)
		}
	case []any:
		data, _ := json.Marshal(v)
		out[prefix] = string(data)
	case nil:
		out[prefix] = ""
	case json.Number:
		out[prefix] = v.String()
	default:
		out[prefix] = fmt.Sprintf("%v", v)
	}
}

func renderTypeScriptType(node *SchemaNode, indent int) string {
	if node == nil {
		return "unknown"
	}

	kinds := nonNullKinds(node)
	parts := make([]string, 0)
	for _, kind := range kinds {
		switch kind {
		case TypeObject:
			parts = append(parts, renderTypeScriptObject(node, indent))
		case TypeArray:
			elem := "unknown"
			if node.Elem != nil {
				elem = renderTypeScriptType(node.Elem, indent)
			}
			parts = append(parts, elem+"[]")
		case TypeString:
			parts = append(parts, "string")
		case TypeBool:
			parts = append(parts, "boolean")
		case TypeInt, TypeNumber:
			parts = append(parts, "number")
		default:
			parts = append(parts, "unknown")
		}
	}
	parts = dedupe(parts)

	if node.Types[TypeNull] {
		parts = append(parts, "null")
	}
	if len(parts) == 0 {
		return "unknown"
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return strings.Join(parts, " | ")
}

func renderTypeScriptObject(node *SchemaNode, indent int) string {
	if len(node.Fields) == 0 {
		return "{ [key: string]: unknown }"
	}

	keys := make([]string, 0, len(node.Fields))
	for k := range node.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	lead := strings.Repeat(" ", indent)
	childLead := strings.Repeat(" ", indent+2)
	var b strings.Builder
	b.WriteString("{\n")
	for _, k := range keys {
		field := node.Fields[k]
		prop := k
		if !isTSIdentifier(k) {
			prop = strconv.Quote(k)
		}
		opt := ""
		if field.Present < node.ObjectCount {
			opt = "?"
		}
		b.WriteString(childLead)
		b.WriteString(prop)
		b.WriteString(opt)
		b.WriteString(": ")
		b.WriteString(renderTypeScriptType(field.Node, indent+2))
		b.WriteString(";\n")
	}
	b.WriteString(lead)
	b.WriteString("}")
	return b.String()
}

type docRow struct {
	Field    string
	Type     string
	Required bool
	Nullable bool
	Example  string
}

func walkDocRows(node *SchemaNode, path string, required bool, rows *[]docRow) {
	if node == nil {
		return
	}

	*rows = append(*rows, docRow{
		Field:    path,
		Type:     renderDocType(node),
		Required: required,
		Nullable: node.Types[TypeNull],
		Example:  formatExample(node.Example),
	})

	if node.Types[TypeObject] {
		keys := make([]string, 0, len(node.Fields))
		for k := range node.Fields {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			field := node.Fields[k]
			childRequired := field.Present == node.ObjectCount
			walkDocRows(field.Node, joinPath(path, k), required && childRequired, rows)
		}
	}
}

func renderDocType(node *SchemaNode) string {
	if node == nil {
		return "unknown"
	}
	kinds := nonNullKinds(node)
	parts := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		switch kind {
		case TypeObject:
			parts = append(parts, "object")
		case TypeArray:
			elem := "unknown"
			if node.Elem != nil {
				elem = renderDocType(node.Elem)
			}
			parts = append(parts, "array<"+elem+">")
		case TypeString:
			parts = append(parts, "string")
		case TypeBool:
			parts = append(parts, "boolean")
		case TypeInt, TypeNumber:
			parts = append(parts, "number")
		default:
			parts = append(parts, "unknown")
		}
	}
	parts = dedupe(parts)
	if node.Types[TypeNull] {
		parts = append(parts, "null")
	}
	if len(parts) == 0 {
		return "unknown"
	}
	return strings.Join(parts, " | ")
}

func nonNullKinds(node *SchemaNode) []ValueType {
	order := []ValueType{TypeObject, TypeArray, TypeString, TypeBool, TypeInt, TypeNumber}
	out := make([]ValueType, 0, len(order))
	for _, typ := range order {
		if node.Types[typ] {
			out = append(out, typ)
		}
	}
	return out
}

func valueType(v any) ValueType {
	switch val := v.(type) {
	case nil:
		return TypeNull
	case bool:
		return TypeBool
	case string:
		return TypeString
	case json.Number:
		if isInteger(val.String()) {
			return TypeInt
		}
		return TypeNumber
	case float64:
		if float64(int64(val)) == val {
			return TypeInt
		}
		return TypeNumber
	case map[string]any:
		return TypeObject
	case []any:
		return TypeArray
	default:
		return TypeString
	}
}

func isInteger(s string) bool {
	if strings.ContainsAny(s, ".eE") {
		return false
	}
	_, err := strconv.ParseInt(s, 10, 64)
	return err == nil
}

func sqlType(types map[ValueType]bool) string {
	if len(types) == 0 {
		return "TEXT"
	}
	if types[TypeObject] || types[TypeArray] || types[TypeString] {
		return "TEXT"
	}
	if types[TypeBool] && !(types[TypeInt] || types[TypeNumber]) {
		return "BOOLEAN"
	}
	if (types[TypeInt] || types[TypeNumber]) && !types[TypeBool] {
		if types[TypeNumber] {
			return "DOUBLE PRECISION"
		}
		return "INTEGER"
	}
	return "TEXT"
}

func sanitizeIdentifier(input string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return "field"
	}
	var b strings.Builder
	for _, r := range strings.ToLower(input) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		out = "field"
	}
	if out[0] >= '0' && out[0] <= '9' {
		out = "f_" + out
	}
	return out
}

func formatIdentifier(input string, dialect string) string {
	id := sanitizeIdentifier(input)
	if dialect == "postgres" {
		return `"` + id + `"`
	}
	return id
}

func joinPath(prefix string, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func dedupe(items []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if !seen[item] {
			seen[item] = true
			out = append(out, item)
		}
	}
	return out
}

func formatExample(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case json.Number:
		return x.String()
	case string:
		return x
	case bool:
		return fmt.Sprintf("%t", x)
	case float64:
		return fmt.Sprintf("%v", x)
	default:
		data, err := json.Marshal(x)
		if err != nil {
			return fmt.Sprintf("%v", x)
		}
		return string(data)
	}
}

func yesNo(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}

func isTSIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		valid := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' || (i > 0 && r >= '0' && r <= '9')
		if !valid {
			return false
		}
	}
	return true
}

func toPascalCase(input string) string {
	splitFn := func(r rune) bool {
		return !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'))
	}
	parts := strings.FieldsFunc(input, splitFn)
	if len(parts) == 0 {
		return defaultName
	}
	for i, p := range parts {
		if p == "" {
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
	}
	return strings.Join(parts, "")
}
