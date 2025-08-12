package applier

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/skeema/mybase"
	"github.com/skeema/skeema/internal/fs"
	"github.com/skeema/skeema/internal/tengo"
	"github.com/skeema/skeema/internal/workspace"
)

func (s ApplierIntegrationSuite) TestJSONWriter(t *testing.T) {
	sourceSQL := func(filename string) {
		t.Helper()
		if _, err := s.d[0].SourceSQL(filepath.Join("testdata/jsontest", filename)); err != nil {
			t.Fatalf("Unexpected error from SourceSQL on %s: %s", filename, err)
		}
	}
	getSchema := func(schemaName string) *tengo.Schema {
		t.Helper()
		schema, err := s.d[0].Schema(schemaName)
		if err != nil {
			t.Fatalf("Unable to obtain schema %s: %s", schemaName, err)
		}
		return schema
	}

	// Use the schema as-is from setup.sql for the "from" side of the diff;
	// make a few modifications to the DB and then use that for the "to" side
	sourceSQL("setup.sql")
	instSchema := getSchema("jsonprint")
	sourceSQL("plan.sql")
	fsSchema := getSchema("jsonprint")

	var buf strings.Builder
	printer := &jsonDiffPrinter{}
	printer.SetWriter(&buf)

	// Hackily set up test args manually
	configMap := map[string]string{
		"allow-unsafe":           "0",
		"ddl-wrapper":            "",
		"alter-wrapper":          "",
		"alter-wrapper-min-size": "0",
		"alter-algorithm":        "",
		"alter-lock":             "",
		"safe-below-size":        "0",
		"connect-options":        "",
		"environment":            "production",
		"foreign-key-checks":     "",
		"verify":                 "true",
		"default-character-set":  "latin1",
		"default-collation":      "latin1_swedish_ci",
		"workspace":              "temp-schema",
		"temp-schema":            "_skeema_tmp",
		"temp-schema-binlog":     "auto",
		"temp-schema-mode":       "regular",
		"temp-schema-threads":    "",
		"reuse-temp-schema":      "false",
		"json":                   "true",
		"dry-run":                "true",

		"exact-match":            "false",
		"compare-metadata":       "false",
		"alter-validate-virtual": "false",
		"lax-column-order":       "false",
		"lax-comments":           "false",
		"partitioning":           "",

		"lint": "false",
	}
	dir := &fs.Dir{
		Path:   "/var/tmp/fakedir",
		Config: mybase.SimpleConfig(configMap),
	}
	target := &Target{
		Instance:   s.d[0].Instance,
		Dir:        dir,
		SchemaName: "jsonprint",
		DesiredSchema: &workspace.Schema{
			Schema: fsSchema,
		},
	}
	diff := tengo.NewSchemaDiff(instSchema, fsSchema)
	if objDiffCount := len(diff.ObjectDiffs()); objDiffCount != 1 {
		t.Fatalf("Expected 4 object diffs, instead found %d", objDiffCount)
	}

	printer.SetDiff(diff)

	plan, err := CreatePlanForTarget(target, diff, tengo.StatementModifiers{})
	if err != nil {
		t.Fatalf("Unexpected fatal error from CreatePlanForTarget: %v", err)
	}

	skipCount := plan.Run(printer)
	if skipCount != 0 {
		t.Fatalf("Expected 0 skipped statements, instead found %d", skipCount)
	}
	if plan.Target != target {
		t.Error("Target field of plan does not point to expected supplied Target")
	}
	if len(plan.Statements) != 1 {
		t.Errorf("Expected plan to contain 1 statement, instead found %d", len(plan.Statements))
	}
	if len(plan.DiffKeys) != 1 {
		t.Errorf("Expected plan to contain 1 object key, instead found %d", len(plan.DiffKeys))
	}

	var parsed JSONDiff
	err = json.Unmarshal([]byte(buf.String()), &parsed)
	if err != nil {
		t.Fatalf("JSON output could not be parsed: %s", err)
	}
	if parsed.Diff == nil {
		t.Fatal("JSON output did not contain a diff")
	}
	if len(parsed.Statements) != 1 {
		t.Fatalf("JSON output did not contain expected 1 statement, instead found %d", len(parsed.Statements))
	}
	if len(parsed.Diff.FromSchema.Tables[0].SecondaryIndexes) != 2 {
		t.Fatalf("JSON output did not contain expected 2 secondary indexes, instead found %d", len(parsed.Diff.FromSchema.Tables[0].SecondaryIndexes))
	}
	if len(parsed.Diff.ToSchema.Tables[0].SecondaryIndexes) != 0 {
		t.Fatalf("JSON output did not contain expected 0 secondary indexes, instead found %d", len(parsed.Diff.FromSchema.Tables[0].SecondaryIndexes))
	}
	toIndexes := parsed.Diff.ToSchema.Tables[0].SecondaryIndexesByName()
	var foundVisible, foundInvisible int
	for _, index := range parsed.Diff.FromSchema.Tables[0].SecondaryIndexes {
		if _, ok := toIndexes[index.Name]; !ok {
			if index.Invisible {
				foundInvisible++
			} else {
				foundVisible++
			}
		}
	}
	if foundVisible != 1 {
		t.Errorf("JSON output did not contain expected 1 visible secondary index, instead found %d", foundVisible)
	}
	if foundInvisible != 1 {
		t.Errorf("JSON output did not contain expected 1 invisible secondary index, instead found %d", foundInvisible)
	}
}
