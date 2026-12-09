package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atombender/go-jsonschema/pkg/generator"
	"github.com/atombender/go-jsonschema/pkg/schemas"
)

func TestMCPToolListMetadataUsesRawJSON(t *testing.T) {
	for _, nested := range []bool{false, true} {
		dir := t.TempDir()
		status := `{"title":"McpServerStatus","type":"object","properties":{"toolListMeta":true,"serverCapabilities":true}}`
		document := status
		if nested {
			document = `{"title":"Response","type":"object","properties":{"status":{"$ref":"#/definitions/McpServerStatus"}},"definitions":{"McpServerStatus":` + status + `}}`
		}
		path := filepath.Join(dir, "schema.json")
		if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
			t.Fatal(err)
		}
		gen, err := generator.New(generator.Config{
			DefaultPackageName: "protocol", DefaultOutputName: "types.go",
			Capitalizations: []string{"MCP"}, OnlyModels: true,
			Loader: protocolSchemaLoader{schemas.NewDefaultCacheLoader(nil, nil)},
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := gen.DoFile(path); err != nil {
			t.Fatal(err)
		}
		sources, err := gen.Sources()
		if err != nil {
			t.Fatal(err)
		}
		source := string(sources["types.go"])
		if !strings.Contains(source, "ToolListMeta json.RawMessage") || !strings.Contains(source, "ServerCapabilities interface{}") || !strings.Contains(source, `"encoding/json"`) {
			t.Fatalf("incorrect opaque field representation (nested=%v):\n%s", nested, source)
		}
	}
}

func TestFeedbackSavePathUsesNativePathString(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "FeedbackSaveParams.json")
	if err := os.WriteFile(path, []byte(`{
		"title":"FeedbackSaveParams","type":"object",
		"properties":{"savePath":{"allOf":[{"$ref":"#/definitions/LegacyAppPathString"}]}},
		"required":["savePath"],"definitions":{"LegacyAppPathString":{"type":"string"}}
	}`), 0o600); err != nil {
		t.Fatal(err)
	}
	gen, err := generator.New(generator.Config{
		DefaultPackageName: "protocol", DefaultOutputName: "types.go", OnlyModels: true,
		Loader: protocolSchemaLoader{schemas.NewDefaultCacheLoader(nil, nil)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := safeDoFile(gen, path); err != nil {
		t.Fatal(err)
	}
	sources, err := gen.Sources()
	if err != nil {
		t.Fatal(err)
	}
	if source := string(sources["types.go"]); !strings.Contains(source, "SavePath LegacyAppPathString") {
		t.Fatalf("feedback path lost its wire type:\n%s", source)
	}
}

func TestHookRunSourceKeepsItsEnum(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "HookRunSummary.json")
	if err := os.WriteFile(path, []byte(`{
		"title":"HookRunSummary","type":"object",
		"properties":{"source":{"allOf":[{"$ref":"#/definitions/HookSource"}],"default":"unknown"}},
		"required":["source"],"definitions":{"HookSource":{"type":"string","enum":["unknown","user"]}}
	}`), 0o600); err != nil {
		t.Fatal(err)
	}
	gen, err := generator.New(generator.Config{
		DefaultPackageName: "protocol", DefaultOutputName: "types.go", OnlyModels: true,
		Loader: protocolSchemaLoader{schemas.NewDefaultCacheLoader(nil, nil)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := safeDoFile(gen, path); err != nil {
		t.Fatal(err)
	}
	sources, err := gen.Sources()
	if err != nil {
		t.Fatal(err)
	}
	if source := string(sources["types.go"]); !strings.Contains(source, "Source HookSource") {
		t.Fatalf("hook source lost its enum:\n%s", source)
	}
}

func TestGenerateProtocolDefaultedFields(t *testing.T) {
	approveEmptyOpaqueInventory(t)
	root := t.TempDir()
	dir := t.TempDir()
	// The upstream models express the optional currency unit as an allOf reference.
	fixtures := map[string]string{
		"ConfigRequirements":        `{"title":"ConfigRequirements","type":"object","properties":{"allowLocal":{"type":"boolean","default":true}}}`,
		"SpendControlLimitSnapshot": `{"title":"SpendControlLimitSnapshot","type":"object","properties":{"unit":{"allOf":[{"$ref":"#/definitions/SpendControlUnit"}],"default":"credit"}},"definitions":{"SpendControlUnit":{"type":"string","enum":["credit","usd"]}}}`,
	}
	for name, schema := range fixtures {
		if err := os.WriteFile(filepath.Join(dir, name+".json"), []byte(schema), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := generateProtocolTypes(dir, root, testCodexCommit, testCodexVersion); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "protocol", "types_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"AllowLocal *bool", "Unit *SpendControlUnit"} {
		if !strings.Contains(string(data), field) {
			t.Errorf("generated models missing %s", field)
		}
	}
}

func TestChangedProtocolDefaultsStopGeneration(t *testing.T) {
	for _, schema := range []string{
		`{"title":"ConfigRequirements","properties":{"allowLocal":{"type":"boolean","default":false}}}`,
		`{"title":"ConfigRequirements","required":["allowLocal"],"properties":{"allowLocal":{"type":"boolean","default":true}}}`,
		`{"title":"SpendControlLimitSnapshot","properties":{"unit":{"allOf":[{"$ref":"#/definitions/SpendControlUnit"}],"default":"usd"}}}`,
		`{"title":"SpendControlLimitSnapshot","properties":{"unit":{"allOf":[{"$ref":"#/definitions/OtherUnit"}],"default":"credit"}}}`,
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "schema.json"), []byte(schema), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := generateProtocolTypes(dir, t.TempDir(), testCodexCommit, testCodexVersion); !errors.Is(err, errProtocolDefault) {
			t.Errorf("generation for %s returned %v", schema, err)
		}
	}
}
