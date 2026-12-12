package main

import (
	"encoding/json"
	"errors"
	"go/format"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/atombender/go-jsonschema/pkg/generator"
)

func TestDiscriminatedUnionSharedRequiredFields(t *testing.T) {
	union, ok, err := parseDiscriminatedUnion("RealtimeItem", []byte(`{
		"required":["id","sessionId"],
		"oneOf":[
			{"properties":{"type":{"enum":["started"]}},"required":["type"]},
			{"properties":{"type":{"enum":["closed"]}},"required":["type","outcome"]}
		]
	}`))
	if err != nil || !ok {
		t.Fatalf("parse union: ok=%v err=%v", ok, err)
	}
	if got := strings.Join(union.Required["closed"], ","); got != "id,outcome,sessionId,type" {
		t.Fatalf("required fields = %s", got)
	}
}

func TestDiscriminatedUnionSingleVariant(t *testing.T) {
	union, ok, err := parseDiscriminatedUnion("ImageGenerationFailure", []byte(`{
		"oneOf":[{"properties":{"type":{"enum":["usageLimitExceeded"]}},"required":["type","limitId"]}]
	}`))
	if err != nil || !ok {
		t.Fatalf("parse union: ok=%v err=%v", ok, err)
	}
	if len(union.Kinds) != 1 || union.Kinds[0] != "usageLimitExceeded" {
		t.Fatalf("kinds = %v", union.Kinds)
	}
}

func TestDiscriminatedUnionNestedRequiredAlternatives(t *testing.T) {
	data := []byte(`{"oneOf":[{"properties":{"type":{"enum":["image"]}},"required":["type"],"anyOf":[{"required":["url"]},{"required":["fileId"]}]}]}`)
	union, ok, err := parseDiscriminatedUnion("UserInput", data)
	if err != nil || !ok {
		t.Fatalf("parse union: %v, %v", ok, err)
	}
	if !reflect.DeepEqual(union.RequiredAlternatives["image"], [][]string{{"url"}, {"fileId"}}) {
		t.Fatalf("alternatives = %v", union.RequiredAlternatives)
	}
	source := renderDiscriminatedUnionTypes(map[string]discriminatedUnion{"UserInput": union}, testCodexCommit)
	if _, err := format.Source(source); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), `requireDiscriminatedUnionAlternative(raw, "UserInput", kind, []string{"url",}, []string{"fileId",})`) {
		t.Fatalf("missing image alternative validation:\n%s", source)
	}
	if _, _, err := parseDiscriminatedUnion("UserInput", []byte(`{"oneOf":[{"properties":{"type":{"enum":["image"]}},"anyOf":[{"$ref":"#/definitions/Image"}]}]}`)); err == nil {
		t.Fatal("accepted unsupported nested anyOf")
	}
}

const testCodexCommit = "0123456789abcdef0123456789abcdef01234567"
const testCodexVersion = "1.2.3"

func TestNamedStringEnumUnionsStayTyped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ApprovalKind.json")
	if err := os.WriteFile(path, []byte(`{"type":"object","properties":{"kind":{"$ref":"#/definitions/CommandExecutionApprovalKind"},"order":{"$ref":"#/definitions/ThreadRealtimeOrder"},"stream":{"$ref":"#/definitions/ProcessOutputStream"}},"definitions":{"CommandExecutionApprovalKind":{"oneOf":[{"type":"string","enum":["command","writeStdin"]},{"type":"string","enum":["humanCommand"],"description":"Requires a fresh human decision."}]},"ThreadRealtimeOrder":{"oneOf":[{"type":"string","enum":["observedAt"],"description":"Sort by observation time."},{"type":"string","enum":["position"]}]},"ProcessOutputStream":{"oneOf":[{"type":"string","enum":["stdout","stderr"]}]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	gen, err := generator.New(generator.Config{DefaultPackageName: "protocol", DefaultOutputName: "types_gen.go", OnlyModels: true})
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
	source := string(sources["types_gen.go"])
	for _, declaration := range []string{
		"type CommandExecutionApprovalKind string",
		`CommandExecutionApprovalKindCommand CommandExecutionApprovalKind = "command"`,
		`CommandExecutionApprovalKindWriteStdin CommandExecutionApprovalKind = "writeStdin"`,
		`CommandExecutionApprovalKindHumanCommand CommandExecutionApprovalKind = "humanCommand"`,
		"type ThreadRealtimeOrder string",
		`ThreadRealtimeOrderObservedAt ThreadRealtimeOrder = "observedAt"`,
		`ThreadRealtimeOrderPosition ThreadRealtimeOrder = "position"`,
	} {
		if !strings.Contains(source, declaration) {
			t.Fatalf("missing typed enum declaration %q:\n%s", declaration, source)
		}
	}
	if !strings.Contains(source, "type ProcessOutputStream interface{}") {
		t.Fatalf("unrelated opaque type changed:\n%s", source)
	}
}

func TestStringEnumUnionDoesNotWidenConstraints(t *testing.T) {
	for _, payload := range []string{
		`{"oneOf":[{"type":"string","enum":["shared"]},{"type":"string","enum":["shared","other"]}]}`,
		`{"oneOf":[{"type":"string","enum":["value"],"minLength":10}]}`,
		`{"oneOf":[{"type":"string","enum":["value"]},{"type":"null"}]}`,
		`{"enum":["restricted"],"oneOf":[{"type":"string","enum":["value"]}]}`,
	} {
		var node map[string]any
		if err := json.Unmarshal([]byte(payload), &node); err != nil {
			t.Fatal(err)
		}
		collapseStringEnumOneOf(node)
		encoded, err := json.Marshal(node)
		if err != nil {
			t.Fatal(err)
		}
		var original map[string]any
		if err := json.Unmarshal([]byte(payload), &original); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(original, node) {
			t.Fatalf("unsupported enum constraints changed: %s -> %s", payload, encoded)
		}
	}
}

func TestNullableRPCParamsPreserveLegacyCall(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ClientRequest.json")
	if err := os.WriteFile(path, []byte(`{"oneOf":[{"properties":{"method":{"enum":["account/usage/read"]},"params":{"anyOf":[{"$ref":"#/definitions/GetAccountTokenUsageParams"},{"type":"null"}]}}}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	methods, err := loadMethods(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(methods) != 1 || methods[0].ParamsType != "*GetAccountTokenUsageParams" {
		t.Fatalf("methods = %#v", methods)
	}
	methods[0].ResponseType = "GetAccountTokenUsageResponse"
	source := string(renderClientRequests(methods, testCodexCommit))
	for _, want := range []string{
		"AccountUsageRead(ctx context.Context)",
		"AccountUsageReadWithParams(ctx context.Context, params *protocol.GetAccountTokenUsageParams)",
		"return c.AccountUsageReadWithParams(ctx, nil)",
	} {
		if !strings.Contains(source, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestUnsupportedRPCParamsUnionFailsClosed(t *testing.T) {
	for _, variants := range []string{
		`[{"$ref":"#/definitions/A"},{"$ref":"#/definitions/B"}]`,
		`[{"$ref":"#/definitions/A"},{"$ref":"#/definitions/B"},{"type":"null"}]`,
	} {
		path := filepath.Join(t.TempDir(), "ClientRequest.json")
		payload := `{"oneOf":[{"properties":{"method":{"enum":["example"]},"params":{"anyOf":` + variants + `}}}]}`
		if err := os.WriteFile(path, []byte(payload), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadMethods(path); err == nil {
			t.Fatal("unsupported union became a parameterless RPC")
		}
	}
}

func TestUnsupportedRPCParamsShapesFailClosed(t *testing.T) {
	for _, shape := range []string{`{"oneOf":[{"$ref":"#/definitions/A"},{"type":"null"}]}`, `{"allOf":[{"$ref":"#/definitions/A"}]}`, `{"type":"object"}`, `{}`, `true`, `false`} {
		path := filepath.Join(t.TempDir(), "rpc.json")
		payload := `{"oneOf":[{"properties":{"method":{"enum":["example"]},"params":` + shape + `}}]}`
		if err := os.WriteFile(path, []byte(payload), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadMethods(path); err == nil {
			t.Errorf("request accepted unsupported params %s", shape)
		}
		if _, err := loadNotifications(path); err == nil {
			t.Errorf("notification accepted unsupported params %s", shape)
		}
	}
}

func TestTypedUnionCannotRegressToOpaque(t *testing.T) {
	for _, name := range []string{"CapabilityRootLocation", "DynamicToolNamespaceTool", "LocalShellAction", "ReasoningItemReasoningSummary"} {
		source := []byte("package protocol\ntype " + name + " interface{}\n")
		err := validateOpaqueGeneratedInterfaces(map[string][]byte{"types.go": source})
		if err == nil || !strings.Contains(err.Error(), "unreviewed interface{}") {
			t.Errorf("%s: expected typed generation guard, got %v", name, err)
		}
	}
	if err := writeFallbackTypes(t.TempDir(), []string{"ClientNotification"}, map[string]struct{}{}, testCodexCommit); err == nil {
		t.Fatal("ClientNotification regressed to an opaque fallback")
	}
}

func TestMethodBaseName(t *testing.T) {
	if got := methodBaseName("account/login/start"); got != "AccountLoginStart" {
		t.Fatalf("unexpected base name: %s", got)
	}
	if got := methodBaseName("turn/started"); got != "TurnStarted" {
		t.Fatalf("unexpected base name: %s", got)
	}
	if got := methodName(""); got != "Unknown" {
		t.Fatalf("expected Unknown, got %s", got)
	}
	for input, want := range map[string]string{
		"McpServerOauthLoginParams": "MCPServerOAuthLoginParams",
		"ThreadIdURL":               "ThreadIDURL",
		"JSONRPCMessage":            "JSONRPCMessage",
		"HttpSseUuid":               "HTTPSSEUUID",
	} {
		if got := canonicalGoName(input); got != want {
			t.Errorf("canonicalGoName(%q) = %q, want %q", input, got, want)
		}
	}
	if got := methodName("mcpServer/oauth/login"); got != "MCPServerOAuthLogin" {
		t.Fatalf("unexpected canonical method name: %s", got)
	}
}

func TestNormalizeGeneratedHeader(t *testing.T) {
	src := []byte("// Code generated by some tool.\n\npackage foo\n")
	normalized := normalizeGeneratedHeader(src, testCodexCommit)
	if !strings.HasPrefix(string(normalized), generatedHeader(testCodexCommit)) {
		t.Fatalf("expected generated header prefix, got %q", string(normalized))
	}
	if !strings.Contains(string(normalized), "package foo") {
		t.Fatalf("expected package line to remain, got %q", string(normalized))
	}

	unchanged := []byte("package bar\n")
	if got := normalizeGeneratedHeader(unchanged, testCodexCommit); string(got) != string(unchanged) {
		t.Fatalf("expected header to remain unchanged, got %q", string(got))
	}
}

func TestDocumentExportedDeclarations(t *testing.T) {
	source := []byte(`package protocol

// Existing schema description.
type Existing struct{}

type Alias = Existing

const (
	ExportedConstant = "value"
	unexportedConstant = "value"
)

var ExportedVariable = Existing{}

func ExportedFunction() {}
func unexportedFunction() {}

func (Existing) MarshalJSON() ([]byte, error) { return nil, nil }
`)

	documented, err := documentExportedDeclarations(source)
	if err != nil {
		t.Fatalf("document exported declarations: %v", err)
	}
	text := string(documented)
	for _, want := range []string{
		"// Existing schema description.\ntype Existing struct{}",
		"// Alias is a generated alias for a Codex app-server protocol type.\ntype Alias = Existing",
		"// ExportedConstant is a generated Codex app-server protocol constant.",
		"// ExportedVariable is a generated Codex app-server protocol variable.\nvar ExportedVariable = Existing{}",
		"// ExportedFunction implements generated Codex app-server protocol behavior.",
		"// MarshalJSON implements generated Codex app-server protocol behavior.\nfunc (Existing) MarshalJSON()",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("documented source missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "// unexportedFunction") || strings.Contains(text, "// unexportedConstant") {
		t.Fatalf("unexported declarations must remain undocumented:\n%s", text)
	}
	if err := validateExportedDeclarationComments(documented); err != nil {
		t.Fatalf("validate documented source: %v", err)
	}
	again, err := documentExportedDeclarations(documented)
	if err != nil {
		t.Fatalf("document source a second time: %v", err)
	}
	if string(again) != string(documented) {
		t.Fatalf("documentation transform is not idempotent:\nfirst:\n%s\nsecond:\n%s", documented, again)
	}
}

func TestDocumentExportedDeclarationsPreservesDeprecation(t *testing.T) {
	source := []byte(`package protocol

// Deprecated: use Current.
type Legacy = Current

type Current struct{}
`)
	documented, err := documentExportedDeclarations(source)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(documented), "// Legacy is a generated alias for a Codex app-server protocol type.\n// Deprecated: use Current.\ntype Legacy = Current") {
		t.Fatalf("deprecation comment was not preserved:\n%s", documented)
	}
}

func TestDocumentExportedDeclarationsRejectsInvalidGo(t *testing.T) {
	if _, err := documentExportedDeclarations([]byte("package protocol\ntype")); err == nil {
		t.Fatal("expected invalid Go source to fail")
	}
}

func TestDocumentExportedDeclarationsRejectsMultipleExportedValues(t *testing.T) {
	source := []byte(`package protocol

var ExportedOne, ExportedTwo = 1, 2
`)
	_, err := documentExportedDeclarations(source)
	if err == nil {
		t.Fatal("expected multiple exported values to fail")
	}
	if want := "multiple exported names ExportedOne, ExportedTwo"; !strings.Contains(err.Error(), want) {
		t.Fatalf("unexpected error %q; want it to contain %q", err, want)
	}
}

func TestValidateExportedDeclarationCommentsRejectsMissingGoDoc(t *testing.T) {
	source := []byte(`package protocol

type MissingType struct{}

const MissingConstant = 1

var MissingVariable = 1

func MissingFunction() {}

func (MissingType) MissingMethod() {}
`)
	err := validateExportedDeclarationComments(source)
	if err == nil {
		t.Fatal("expected undocumented exported declarations to fail")
	}
	want := "exported declarations missing name-leading GoDoc: MissingConstant, MissingFunction, MissingMethod, MissingType, MissingVariable"
	if err.Error() != want {
		t.Fatalf("unexpected error:\n got: %q\nwant: %q", err, want)
	}
}

func TestCommittedGeneratedProtocolDeclarationsHaveGoDoc(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "protocol", "*_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("expected committed generated protocol files")
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := validateExportedDeclarationComments(data); err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
}

func TestRefName(t *testing.T) {
	if got := refName("#/definitions/Foo"); got != "Foo" {
		t.Fatalf("unexpected ref name: %s", got)
	}
	if got := refName("Bar"); got != "Bar" {
		t.Fatalf("unexpected ref name: %s", got)
	}
}

func TestResolveResponseType(t *testing.T) {
	defs := map[string]struct{}{
		"FooResponse": {},
		"BarResponse": {},
		"ExternalAgentConfigImportHistoriesReadResponse": {},
		"GetAccountTokenUsageResponse":                   {},
		"GetWorkspaceMessagesResponse":                   {},
	}
	method := rpcMethod{Method: "foo", ParamsType: "FooParams"}
	resp, err := resolveResponseType(method, defs, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp != "FooResponse" {
		t.Fatalf("unexpected response type: %s", resp)
	}

	override := map[string]string{"foo": "OverrideResponse"}
	resp, err = resolveResponseType(method, defs, override)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp != "OverrideResponse" {
		t.Fatalf("unexpected override response type: %s", resp)
	}

	resp, err = resolveResponseType(rpcMethod{Method: "account/usage/read"}, defs, clientResponseOverrides())
	if err != nil {
		t.Fatalf("unexpected account usage error: %v", err)
	}
	if resp != "GetAccountTokenUsageResponse" {
		t.Fatalf("unexpected account usage response type: %s", resp)
	}

	resp, err = resolveResponseType(rpcMethod{Method: "account/workspaceMessages/read"}, defs, clientResponseOverrides())
	if err != nil {
		t.Fatalf("unexpected workspace messages error: %v", err)
	}
	if resp != "GetWorkspaceMessagesResponse" {
		t.Fatalf("unexpected workspace messages response type: %s", resp)
	}

	resp, err = resolveResponseType(rpcMethod{Method: "externalAgentConfig/import/readHistories"}, defs, clientResponseOverrides())
	if err != nil {
		t.Fatalf("unexpected external agent config import histories error: %v", err)
	}
	if resp != "ExternalAgentConfigImportHistoriesReadResponse" {
		t.Fatalf("unexpected external agent config import histories response type: %s", resp)
	}

	_, err = resolveResponseType(rpcMethod{Method: "missing"}, defs, nil)
	if err == nil {
		t.Fatalf("expected error for missing response type")
	}
}

func TestBuildRPCMethods(t *testing.T) {
	defs := map[string]struct{}{
		"FooResponse": {},
	}
	methods := []rpcMethod{{Method: "foo", ParamsType: "FooParams"}}
	out, err := buildRPCMethods(methods, defs, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out[0].ResponseType != "FooResponse" {
		t.Fatalf("unexpected response type: %s", out[0].ResponseType)
	}
}

func TestLoadMethodsAndNotifications(t *testing.T) {
	dir := t.TempDir()
	methodPath := filepath.Join(dir, "ClientRequest.json")
	payload := oneOfSchema{
		OneOf: []schemaVariant{
			{Properties: map[string]schemaProperty{"method": {Enum: []string{"foo/bar"}}, "params": {Ref: "#/definitions/FooParams"}}},
			{Properties: map[string]schemaProperty{"method": {Enum: []string{"baz"}}, "params": {Type: "null"}}},
		},
	}
	writeJSON(t, methodPath, payload)

	methods, err := loadMethods(methodPath)
	if err != nil {
		t.Fatalf("loadMethods error: %v", err)
	}
	if len(methods) != 2 {
		t.Fatalf("expected 2 methods, got %d", len(methods))
	}
	if methods[0].Method != "baz" || methods[1].Method != "foo/bar" {
		t.Fatalf("unexpected methods: %#v", methods)
	}

	notifyPath := filepath.Join(dir, "ServerNotification.json")
	writeJSON(t, notifyPath, payload)
	notes, err := loadNotifications(notifyPath)
	if err != nil {
		t.Fatalf("loadNotifications error: %v", err)
	}
	if len(notes) != 2 || notes[0].Method != "baz" {
		t.Fatalf("unexpected notifications: %#v", notes)
	}
}

func TestStripAndSanitize(t *testing.T) {
	input := map[string]any{
		"oneOf": []any{map[string]any{"type": "string"}},
		"anyOf": []any{map[string]any{"type": "number"}},
		"nested": map[string]any{
			"oneOf": []any{map[string]any{"type": "object"}},
		},
		"nullableReference": map[string]any{
			"anyOf": []any{
				map[string]any{"$ref": "#/definitions/TokenUsageBreakdown"},
				map[string]any{"type": "null"},
			},
		},
		"definitions": map[string]any{
			"AppMetadata": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"developer": map[string]any{"type": []any{"string", "null"}},
				},
			},
			"ThreadMetadataUpdateParams": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"threadId": map[string]any{"type": "string"},
				},
			},
		},
	}
	stripSubschemas(input)
	if _, ok := input["oneOf"]; ok {
		t.Fatalf("expected oneOf removed")
	}
	if _, ok := input["anyOf"]; ok {
		t.Fatalf("expected anyOf removed")
	}
	nested := input["nested"].(map[string]any)
	if _, ok := nested["oneOf"]; ok {
		t.Fatalf("expected nested oneOf removed")
	}
	nullableReference := input["nullableReference"].(map[string]any)
	if got := nullableReference["$ref"]; got != "#/definitions/TokenUsageBreakdown" {
		t.Fatalf("nullable reference = %v, want preserved reference", got)
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "schema.json")
	writeJSON(t, path, input)

	sanitized, cleanup, err := sanitizeSchemaFile(path)
	if err != nil {
		t.Fatalf("sanitizeSchemaFile error: %v", err)
	}
	defer cleanup()

	data, err := os.ReadFile(sanitized)
	if err != nil {
		t.Fatalf("read sanitized file: %v", err)
	}
	if strings.Contains(string(data), "oneOf") || strings.Contains(string(data), "anyOf") {
		t.Fatalf("expected oneOf/anyOf stripped from sanitized file")
	}
	var sanitizedSchema map[string]any
	if err := json.Unmarshal(data, &sanitizedSchema); err != nil {
		t.Fatalf("decode sanitized file: %v", err)
	}
	definitions := sanitizedSchema["definitions"].(map[string]any)
	appMetadata := definitions["AppMetadata"].(map[string]any)
	properties := appMetadata["properties"].(map[string]any)
	firstPartyType, ok := properties["firstPartyType"].(map[string]any)
	if !ok {
		t.Fatalf("removed AppMetadata.firstPartyType compatibility field was not restored")
	}
	if description, _ := firstPartyType["description"].(string); !strings.HasPrefix(description, "Deprecated:") {
		t.Fatalf("compatibility field description = %q, want deprecation", description)
	}
	metadataParams := definitions["ThreadMetadataUpdateParams"].(map[string]any)
	metadataProperties := metadataParams["properties"].(map[string]any)
	isPinned, ok := metadataProperties["isPinned"].(map[string]any)
	if !ok {
		t.Fatal("removed ThreadMetadataUpdateParams.isPinned compatibility field was not restored")
	}
	if description, _ := isPinned["description"].(string); !strings.HasPrefix(description, "Deprecated:") {
		t.Fatalf("isPinned compatibility description = %q, want deprecation", description)
	}
}

func TestDeprecateSanitizedFallbacks(t *testing.T) {
	source := []byte("package protocol\n\ntype SanitizedMCPThingJSON struct{}\ntype SanitizedNestedJSON struct{}\n")
	got := string(deprecateSanitizedFallbacks(source, map[string]string{
		"SanitizedMCPThingJSON": "MCPThing",
	}))
	if !strings.Contains(got, "// Deprecated: use MCPThing.\ntype SanitizedMCPThingJSON") {
		t.Fatalf("missing deprecation comment:\n%s", got)
	}
	if strings.Contains(got, "Deprecated: use SanitizedNestedJSON") {
		t.Fatalf("unexpected nested-type deprecation:\n%s", got)
	}
}

func TestWriteCompatibilityAliases(t *testing.T) {
	dir := t.TempDir()
	generated := map[string]struct{}{
		"ExternalAgentConfigImportHistoryRecordSuccessParams":    {},
		"ExternalAgentConfigImportHistoryRecordTypeResultParams": {},
		"MCPServerOAuthLoginParams":                              {},
		"SanitizedMCPServerOAuthLoginResponseJSON":               {},
	}
	for name := range protocolAliasNames(generated, nil) {
		generated[name] = struct{}{}
	}
	if err := writeCompatibilityAliases(dir, generated, testCodexCommit); err != nil {
		t.Fatalf("write compatibility aliases: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "compatibility_gen.go"))
	if err != nil {
		t.Fatalf("read compatibility aliases: %v", err)
	}
	text := string(data)
	for _, want := range []string{
		"type MCPServerOauthLoginParams = MCPServerOAuthLoginParams",
		"type SanitizedMCPServerOauthLoginResponse = SanitizedMCPServerOAuthLoginResponse",
		"type AmazonBedrockCredentialSource string",
		"const AmazonBedrockCredentialSourceAwsManaged AmazonBedrockCredentialSource = \"awsManaged\"",
		"const AmazonBedrockCredentialSourceCodexManaged AmazonBedrockCredentialSource = \"codexManaged\"",
		"//go:fix inline\nconst ClientRequestKindMcpServerOauthLogin = ClientRequestKindMCPServerOAuthLogin",
		"Deprecated: use MCPServerOAuthLoginParams.",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("compatibility output missing %q:\n%s", want, text)
		}
	}
}

func TestValidateManualStructSchemaCoverageReportsAllMissingFields(t *testing.T) {
	repoRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repoRoot, "protocol"), 0o755); err != nil {
		t.Fatal(err)
	}
	manualSource := []byte("package protocol\n\ntype Example struct {\n\tPresent string `json:\"present\"`\n\tRequiredOmitted string `json:\"requiredOmitted,omitempty\"`\n}\n")
	if err := os.WriteFile(filepath.Join(repoRoot, "protocol", "manual_types.go"), manualSource, 0o644); err != nil {
		t.Fatal(err)
	}
	schemaDir := t.TempDir()
	writeJSON(t, filepath.Join(schemaDir, "Bundle.json"), map[string]any{
		"title": "Bundle",
		"definitions": map[string]any{
			"Example": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"present":         map[string]any{"type": "string"},
					"requiredOmitted": map[string]any{"type": "string"},
					"missingOne":      map[string]any{"type": "string"},
					"missingTwo":      map[string]any{"type": "string"},
				},
				"required": []string{"requiredOmitted"},
			},
		},
	})

	originalRequired := requiredManualSchemaCoverage
	requiredManualSchemaCoverage = map[string]struct{}{"Example": {}}
	t.Cleanup(func() { requiredManualSchemaCoverage = originalRequired })

	err := validateManualStructSchemaCoverage(schemaDir, repoRoot)
	if err == nil {
		t.Fatal("expected missing schema properties")
	}
	for _, want := range []string{
		"Example missing: missingOne, missingTwo",
		"Example required with omitempty: requiredOmitted",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not contain %q", err, want)
		}
	}
}

func TestStripSubschemasHandlesArrays(t *testing.T) {
	input := []any{
		map[string]any{"oneOf": []any{map[string]any{"type": "string"}}},
		map[string]any{"nested": []any{map[string]any{"anyOf": []any{map[string]any{"type": "number"}}}}},
	}
	stripSubschemas(input)
	if _, ok := input[0].(map[string]any)["oneOf"]; ok {
		t.Fatalf("expected oneOf removed from array child")
	}
	nested := input[1].(map[string]any)["nested"].([]any)[0].(map[string]any)
	if _, ok := nested["anyOf"]; ok {
		t.Fatalf("expected anyOf removed from nested array child")
	}
}

func TestSanitizeSchemaFileErrors(t *testing.T) {
	if _, _, err := sanitizeSchemaFile(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatalf("expected missing file error")
	}

	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte("{bad"), 0o644); err != nil {
		t.Fatalf("write bad schema: %v", err)
	}
	if _, _, err := sanitizeSchemaFile(path); err == nil {
		t.Fatalf("expected invalid json error")
	}
}

func TestCollectGeneratedTypes(t *testing.T) {
	sources := map[string][]byte{
		"a.go": []byte("package protocol\n\ntype Foo struct{}\n"),
		"b.go": []byte("package protocol\n\ntype Bar interface{}\n"),
	}
	generated := collectGeneratedTypes(sources)
	if _, ok := generated["Foo"]; !ok {
		t.Fatalf("expected Foo in generated types")
	}
	if _, ok := generated["Bar"]; !ok {
		t.Fatalf("expected Bar in generated types")
	}
}

func TestWriteFallbackTypesAndAliases(t *testing.T) {
	dir := t.TempDir()
	generated := map[string]struct{}{
		"KnownJSON":            {},
		"SanitizedMissingJSON": {},
	}
	fallbacks := []string{"Missing", "CodexAppServerProtocolV2"}

	if err := writeFallbackTypes(dir, fallbacks, generated, testCodexCommit); err != nil {
		t.Fatalf("writeFallbackTypes error: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "fallback_gen.go"))
	if err != nil {
		t.Fatalf("read fallback file: %v", err)
	}
	if !strings.Contains(string(data), "Source codex commit: "+testCodexCommit) {
		t.Fatalf("expected codex commit header")
	}
	if !strings.Contains(string(data), "type Missing = SanitizedMissingJSON") {
		t.Fatalf("expected Missing alias fallback")
	}
	if !strings.Contains(string(data), "type CodexAppServerProtocolV2 interface{}") {
		t.Fatalf("expected allowlisted interface fallback")
	}

	if err := writeProtocolAliases(dir, generated, fallbacks, testCodexCommit); err != nil {
		t.Fatalf("writeProtocolAliases error: %v", err)
	}
	aliasData, err := os.ReadFile(filepath.Join(dir, "aliases_gen.go"))
	if err != nil {
		t.Fatalf("read alias file: %v", err)
	}
	if !strings.Contains(string(aliasData), "type Known = KnownJSON") {
		t.Fatalf("expected alias for Known")
	}
}

func TestRejectsUnreviewedInterfaceFallbacks(t *testing.T) {
	dir := t.TempDir()
	if err := writeFallbackTypes(dir, []string{"NewOpaqueType"}, map[string]struct{}{}, testCodexCommit); err == nil {
		t.Fatalf("expected unreviewed fallback to fail")
	}
	if err := validateOpaqueGeneratedInterfaces(map[string][]byte{"types.go": []byte("package protocol\ntype NewOpaqueType interface{}\n")}); err == nil {
		t.Fatalf("expected unreviewed generated interface to fail")
	}
	originalDigest := approvedOpaqueInterfaceInventorySHA256
	t.Cleanup(func() { approvedOpaqueInterfaceInventorySHA256 = originalDigest })
	approvedOpaqueInterfaceInventorySHA256 = "not-the-current-inventory"
	for name, source := range map[string]string{
		"struct field":    "package protocol\ntype Example struct { Value interface{} }\n",
		"collection type": "package protocol\ntype Example map[string]interface{}\n",
	} {
		t.Run(name, func(t *testing.T) {
			err := validateOpaqueGeneratedInterfaces(map[string][]byte{"types.go": []byte(source)})
			if err == nil || !strings.Contains(err.Error(), "opaque generated interface inventory changed") {
				t.Fatalf("expected unreviewed opaque inventory to fail, got %v", err)
			}
		})
	}
}

func TestRenderHelpers(t *testing.T) {
	methods := []rpcMethod{
		{Method: "foo/bar", ParamsType: "FooParams", ResponseType: "FooResponse"},
		{Method: "mcpServer/elicitation/request", ParamsType: "MCPServerElicitationRequestParams", ResponseType: "MCPServerElicitationRequestResponse"},
	}
	client := string(renderClientRequests(methods, testCodexCommit))
	if !strings.Contains(client, "Source codex commit: "+testCodexCommit) {
		t.Fatalf("expected codex commit header")
	}
	if !strings.Contains(client, "func (c *Client) FooBar") {
		t.Fatalf("expected client method")
	}
	if !strings.Contains(client, "BuildClientRequest") {
		t.Fatalf("expected BuildClientRequest")
	}

	server := string(renderServerRequests(methods, testCodexCommit))
	if !strings.Contains(server, "ServerRequestMethodError") {
		t.Fatalf("expected typed server dispatch error")
	}
	if !strings.Contains(server, "UnimplementedServerRequestHandler") {
		t.Fatalf("expected forward-compatible server handler")
	}
	for _, want := range []string{
		"type MCPServerElicitationRequestHandler interface",
		"handler.(MCPServerElicitationRequestHandler)",
		"canonicalHandler.MCPServerElicitationRequest(ctx, params)",
	} {
		if !strings.Contains(server, want) {
			t.Fatalf("server request output missing %q:\n%s", want, server)
		}
	}

	notes := string(renderNotifications([]rpcNotification{{Method: "turn/started", ParamsType: "TurnStartedNotification"}}, testCodexCommit))
	if !strings.Contains(notes, "turn/started") {
		t.Fatalf("expected notification method")
	}
}

func TestSchemaTitleAndDefinitions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "schema.json")
	writeJSON(t, path, map[string]any{
		"title": "MySchema",
		"definitions": map[string]any{
			"Thing": map[string]any{"type": "object"},
		},
	})

	title, err := schemaTitle(path)
	if err != nil {
		t.Fatalf("schemaTitle error: %v", err)
	}
	if title != "MySchema" {
		t.Fatalf("unexpected title: %s", title)
	}

	defs, err := parseDefinitionNames(dir)
	if err != nil {
		t.Fatalf("parseDefinitionNames error: %v", err)
	}
	if _, ok := defs["MySchema"]; !ok {
		t.Fatalf("expected title in defs")
	}
	if _, ok := defs["Thing"]; !ok {
		t.Fatalf("expected definition in defs")
	}
}

func TestSchemaTitleErrors(t *testing.T) {
	if _, err := schemaTitle(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatalf("expected missing file error")
	}

	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte("{bad"), 0o644); err != nil {
		t.Fatalf("write bad schema: %v", err)
	}
	if _, err := schemaTitle(path); err == nil {
		t.Fatalf("expected invalid json error")
	}
}

func TestParseDefinitionNamesInvalidJSON(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte("{bad"), 0o644); err != nil {
		t.Fatalf("write bad schema: %v", err)
	}
	if _, err := parseDefinitionNames(dir); err == nil {
		t.Fatalf("expected invalid json error")
	}
}

func TestFindSchemaFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.json"), []byte("{}"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	files, err := findSchemaFiles(dir)
	if err != nil {
		t.Fatalf("findSchemaFiles error: %v", err)
	}
	if len(files) != 1 || !strings.HasSuffix(files[0], "a.json") {
		t.Fatalf("unexpected files: %#v", files)
	}
}

func TestFindSchemaFilesMissingDir(t *testing.T) {
	if _, err := findSchemaFiles(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatalf("expected missing directory error")
	}
}

func TestWriteFileAndExists(t *testing.T) {
	dir := t.TempDir()
	if err := writeFile(dir, "out.txt", []byte("hello")); err != nil {
		t.Fatalf("writeFile error: %v", err)
	}
	if !exists(filepath.Join(dir, "out.txt")) {
		t.Fatalf("expected file to exist")
	}
	if exists(filepath.Join(dir, "missing.txt")) {
		t.Fatalf("expected missing file to be absent")
	}
}

func TestWriteGoFileFormatsAndRejectsInvalidSource(t *testing.T) {
	dir := t.TempDir()
	if err := writeGoFile(dir, "formatted.go", []byte("package example\n\nfunc f(){println(\"ok\")}\n")); err != nil {
		t.Fatalf("writeGoFile error: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "formatted.go"))
	if err != nil {
		t.Fatalf("read formatted file: %v", err)
	}
	if !strings.Contains(string(data), "func f() { println(\"ok\") }") {
		t.Fatalf("generated source was not formatted:\n%s", data)
	}

	if err := writeGoFile(dir, "invalid.go", []byte("package")); err == nil {
		t.Fatalf("expected invalid Go source error")
	}
	if exists(filepath.Join(dir, "invalid.go")) {
		t.Fatalf("invalid Go source should not be written")
	}
}

func TestRenderSupportedUnionTypes(t *testing.T) {
	unions, err := collectDiscriminatedUnions("testdata", false)
	if err != nil {
		t.Fatalf("collectDiscriminatedUnions error: %v", err)
	}
	source := renderDiscriminatedUnionTypes(unions, testCodexCommit)
	formatted, err := format.Source(source)
	if err != nil {
		t.Fatalf("rendered union source is invalid Go: %v\n%s", err, source)
	}
	text := string(formatted)
	for _, want := range []string{
		"type SandboxPolicy struct",
		"UserInputKindText",
		"ThreadStatusKindActive",
		"ResponseItemKindMessage",
		"func decodeDiscriminatedUnion",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("rendered union source missing %q", want)
		}
	}
}

func TestExternalUnionInventoryWhenConfigured(t *testing.T) {
	schemaDir := os.Getenv("CODEX_SCHEMA_TEST_DIR")
	if schemaDir == "" {
		t.Skip("set CODEX_SCHEMA_TEST_DIR to verify an exported production schema inventory")
	}
	if err := validateUnionInventory(schemaDir); err != nil {
		t.Fatal(err)
	}
}

func TestExternalManualStructSchemaCoverageWhenConfigured(t *testing.T) {
	schemaDir := os.Getenv("CODEX_SCHEMA_TEST_DIR")
	if schemaDir == "" {
		t.Skip("set CODEX_SCHEMA_TEST_DIR to verify manual structs against exported production schemas")
	}
	root, err := repoRoot()
	if err != nil {
		t.Fatal(err)
	}
	if err := validateManualStructSchemaCoverage(schemaDir, root); err != nil {
		t.Fatal(err)
	}

	// ThreadTurnsListResponse.Data remains []Turn. The list schema now
	// names its items separately, so ordinary Turn coverage can miss drift.
	data, err := os.ReadFile(filepath.Join(schemaDir, "codex_app_server_protocol.v2.schemas.json"))
	if err != nil {
		t.Fatal(err)
	}
	var bundle map[string]any
	if err := json.Unmarshal(data, &bundle); err != nil {
		t.Fatal(err)
	}
	objects := namedSchemaObjects(bundle)
	items, ok := resolveSchemaReference(bundle, "#/definitions/ThreadTurnsListResponse/properties/data/items")
	if !ok || items["$ref"] != "#/definitions/ThreadTurnsListTurn" || objects["Turn"] == nil ||
		!reflect.DeepEqual(objects["Turn"], objects["ThreadTurnsListTurn"]) {
		t.Fatal("review ThreadTurnsListResponse.Data against the current Turn and list item schemas")
	}
}

func TestUnapprovedUnionInventoryFailsClosed(t *testing.T) {
	err := validateUnionInventory("testdata")
	if err == nil || !strings.Contains(err.Error(), "schema union inventory changed") {
		t.Fatalf("expected unapproved union inventory error, got %v", err)
	}
}

func TestRequiredUnionEnforcementDoesNotFailOpen(t *testing.T) {
	dir := t.TempDir()
	data := []byte(`{"definitions":{"UserInput":{"oneOf":[{"properties":{"type":{"enum":["text"]}}},{"properties":{"type":{"enum":["image"]}}}]}}}`)
	if err := os.WriteFile(filepath.Join(dir, "partial.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := collectDiscriminatedUnions(dir, true)
	if err == nil || !strings.Contains(err.Error(), "required discriminated union") {
		t.Fatalf("expected missing required union error, got %v", err)
	}
}

func TestSkipSchemaFiles(t *testing.T) {
	skip := skipSchemaFiles()
	if !skip["JSONRPCMessage.json"] {
		t.Fatalf("expected JSONRPCMessage.json to be skipped")
	}
	if skip["Other.json"] {
		t.Fatalf("unexpected skip for Other.json")
	}
}

func TestRepoRoot(t *testing.T) {
	root, err := repoRoot()
	if err != nil {
		t.Fatalf("repoRoot error: %v", err)
	}
	if !exists(filepath.Join(root, "go.mod")) {
		t.Fatalf("expected go.mod in repo root")
	}
	if !exists(filepath.Join(root, "internal", "codegen", "main.go")) {
		t.Fatalf("expected internal/codegen/main.go in repo root")
	}
}

func TestCodexRepoRootDefault(t *testing.T) {
	base := t.TempDir()
	sdkRoot := filepath.Join(base, "codex-sdk-go")
	codexRoot := filepath.Join(base, "codex")
	t.Setenv(codexRepoRootEnv, "")
	if err := os.MkdirAll(filepath.Join(sdkRoot, "internal"), 0o755); err != nil {
		t.Fatalf("mkdir sdk root: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(codexRoot, "codex-rs"), 0o755); err != nil {
		t.Fatalf("mkdir codex root: %v", err)
	}

	got, err := codexRepoRoot(sdkRoot)
	if err != nil {
		t.Fatalf("codexRepoRoot error: %v", err)
	}
	if got != codexRoot {
		t.Fatalf("unexpected codex root: got %q want %q", got, codexRoot)
	}
}

func TestCodexRepoRootFromEnv(t *testing.T) {
	base := t.TempDir()
	sdkRoot := filepath.Join(base, "codex-sdk-go")
	custom := filepath.Join("deps", "codex-source")
	expected := filepath.Join(sdkRoot, custom)
	if err := os.MkdirAll(filepath.Join(expected, "codex-rs"), 0o755); err != nil {
		t.Fatalf("mkdir codex root: %v", err)
	}

	t.Setenv(codexRepoRootEnv, custom)
	got, err := codexRepoRoot(sdkRoot)
	if err != nil {
		t.Fatalf("codexRepoRoot error: %v", err)
	}
	if got != expected {
		t.Fatalf("unexpected codex root: got %q want %q", got, expected)
	}
}

func TestCodexRepoRootErrors(t *testing.T) {
	base := t.TempDir()
	t.Setenv(codexRepoRootEnv, "missing")
	if _, err := codexRepoRoot(base); err == nil || !strings.Contains(err.Error(), codexRepoRootEnv) {
		t.Fatalf("expected env root error, got %v", err)
	}

	t.Setenv(codexRepoRootEnv, "")
	if _, err := codexRepoRoot(base); err == nil || !strings.Contains(err.Error(), "could not find codex checkout") {
		t.Fatalf("expected default root error, got %v", err)
	}
}

func TestCodexSourceForGenerationDefault(t *testing.T) {
	t.Setenv(codexRepoRefEnv, "")
	codexRoot := filepath.Join(t.TempDir(), "codex")

	got, cleanup, err := codexSourceForGeneration(codexRoot, t.TempDir())
	if err != nil {
		t.Fatalf("codexSourceForGeneration error: %v", err)
	}
	if got != codexRoot {
		t.Fatalf("unexpected source root: got %q want %q", got, codexRoot)
	}
	cleanup()
}

func TestCodexSourceForGenerationPinnedRef(t *testing.T) {
	base := t.TempDir()
	codexRoot := filepath.Join(base, "codex")
	tempDir := filepath.Join(base, "temp")
	ref := "v1.2.3"
	worktreeDir := filepath.Join(tempDir, "codex-source")
	var calls [][]string

	withGitCombinedOutput(t, func(args ...string) ([]byte, error) {
		calls = append(calls, append([]string(nil), args...))
		switch len(calls) {
		case 1:
			want := []string{"-C", codexRoot, "worktree", "add", "--detach", worktreeDir, ref}
			if strings.Join(args, "\x00") != strings.Join(want, "\x00") {
				t.Fatalf("unexpected add args: %#v", args)
			}
			if err := os.MkdirAll(filepath.Join(worktreeDir, "codex-rs"), 0o755); err != nil {
				t.Fatalf("mkdir worktree: %v", err)
			}
			return nil, nil
		case 2:
			want := []string{"-C", codexRoot, "worktree", "remove", "--force", worktreeDir}
			if strings.Join(args, "\x00") != strings.Join(want, "\x00") {
				t.Fatalf("unexpected remove args: %#v", args)
			}
			return nil, nil
		default:
			t.Fatalf("unexpected git call: %#v", args)
			return nil, nil
		}
	})

	t.Setenv(codexRepoRefEnv, ref)
	got, cleanup, err := codexSourceForGeneration(codexRoot, tempDir)
	if err != nil {
		t.Fatalf("codexSourceForGeneration error: %v", err)
	}
	if got != worktreeDir {
		t.Fatalf("unexpected source root: got %q want %q", got, worktreeDir)
	}
	cleanup()
	if len(calls) != 2 {
		t.Fatalf("expected add and remove calls, got %d", len(calls))
	}
}

func TestCodexSourceForGenerationPinnedRefError(t *testing.T) {
	withGitCombinedOutput(t, func(args ...string) ([]byte, error) {
		return []byte("unknown revision"), os.ErrNotExist
	})

	t.Setenv(codexRepoRefEnv, "missing-tag")
	_, _, err := codexSourceForGeneration(filepath.Join(t.TempDir(), "codex"), t.TempDir())
	if err == nil {
		t.Fatalf("expected error")
	}
	if !strings.Contains(err.Error(), "create codex worktree: unknown revision") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCodexSourceForGenerationPinnedRefMissingCodexRS(t *testing.T) {
	var removed bool
	withGitCombinedOutput(t, func(args ...string) ([]byte, error) {
		if len(args) >= 4 && args[2] == "worktree" && args[3] == "remove" {
			removed = true
		}
		return nil, nil
	})

	t.Setenv(codexRepoRefEnv, "ref-without-codex-rs")
	_, _, err := codexSourceForGeneration(filepath.Join(t.TempDir(), "codex"), t.TempDir())
	if err == nil || !strings.Contains(err.Error(), codexRepoRefEnv) {
		t.Fatalf("expected missing codex-rs error, got %v", err)
	}
	if !removed {
		t.Fatalf("expected cleanup to remove worktree")
	}
}

func TestCodexCommitHashError(t *testing.T) {
	_, err := codexCommitHash(t.TempDir())
	if err == nil {
		t.Fatalf("expected codexCommitHash error")
	}
}

func TestCodexCommitHashSuccessAndEmpty(t *testing.T) {
	withGitCombinedOutput(t, func(args ...string) ([]byte, error) {
		return []byte("abc123\n"), nil
	})
	hash, err := codexCommitHash(t.TempDir())
	if err != nil {
		t.Fatalf("codexCommitHash error: %v", err)
	}
	if hash != "abc123" {
		t.Fatalf("unexpected hash: %q", hash)
	}

	withGitCombinedOutput(t, func(args ...string) ([]byte, error) {
		return []byte(" \n"), nil
	})
	if _, err := codexCommitHash(t.TempDir()); err == nil || !strings.Contains(err.Error(), "empty hash") {
		t.Fatalf("expected empty hash error, got %v", err)
	}
}

func TestGitCommandError(t *testing.T) {
	err := gitCommandError("do thing", nil, errors.New("boom"))
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected wrapped error, got %v", err)
	}

	err = gitCommandError("do thing", []byte("details\n"), errors.New("boom"))
	if err == nil || err.Error() != "do thing: details" {
		t.Fatalf("unexpected command output error: %v", err)
	}
}

func TestSafeDoFile(t *testing.T) {
	dir := t.TempDir()
	schema := map[string]any{
		"title": "Foo",
		"type":  "object",
		"properties": map[string]any{
			"name": map[string]any{"type": "string"},
		},
	}
	path := filepath.Join(dir, "Foo.json")
	writeJSON(t, path, schema)

	gen, err := generator.New(generator.Config{
		DefaultPackageName: "protocol",
		DefaultOutputName:  "types_gen.go",
		OnlyModels:         true,
	})
	if err != nil {
		t.Fatalf("generator.New error: %v", err)
	}
	if err := safeDoFile(gen, path); err != nil {
		t.Fatalf("safeDoFile error: %v", err)
	}
	sources, err := gen.Sources()
	if err != nil {
		t.Fatalf("sources error: %v", err)
	}
	if len(sources) == 0 {
		t.Fatalf("expected generated sources")
	}
}

func TestParamsType(t *testing.T) {
	if got := paramsType(""); got != "struct{}" {
		t.Fatalf("unexpected params type: %s", got)
	}
	if got := paramsType("Foo"); got != "protocol.Foo" {
		t.Fatalf("unexpected params type: %s", got)
	}
}

func TestGenerateProtocolTypes(t *testing.T) {
	approveEmptyOpaqueInventory(t)
	root := t.TempDir()
	schemaDir := filepath.Join(root, "schemas")
	if err := os.MkdirAll(schemaDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	writeJSON(t, filepath.Join(schemaDir, "Foo.json"), map[string]any{
		"title": "Foo",
		"type":  "object",
		"properties": map[string]any{
			"name": map[string]any{"type": "string"},
		},
	})

	if err := generateProtocolTypes(schemaDir, root, testCodexCommit, testCodexVersion); err != nil {
		t.Fatalf("generateProtocolTypes error: %v", err)
	}
	if !exists(filepath.Join(root, "protocol", "types_gen.go")) {
		t.Fatalf("expected types_gen.go output")
	}
	if !exists(filepath.Join(root, "protocol", "metadata_gen.go")) {
		t.Fatalf("expected metadata_gen.go output")
	}
	typesData, err := os.ReadFile(filepath.Join(root, "protocol", "types_gen.go"))
	if err != nil {
		t.Fatalf("read generated protocol file: %v", err)
	}
	if !strings.Contains(string(typesData), "Source codex commit: "+testCodexCommit) {
		t.Fatalf("expected codex commit header in protocol output")
	}
	metadataData, err := os.ReadFile(filepath.Join(root, "protocol", "metadata_gen.go"))
	if err != nil {
		t.Fatalf("read generated metadata file: %v", err)
	}
	if !strings.Contains(string(metadataData), `GeneratedCodexVersion = "`+testCodexVersion+`"`) {
		t.Fatalf("expected codex version metadata, got %s", metadataData)
	}
}

func TestGenerateProtocolTypesSkipsManualTypes(t *testing.T) {
	approveEmptyOpaqueInventory(t)
	root := t.TempDir()
	schemaDir := filepath.Join(root, "schemas")
	if err := os.MkdirAll(schemaDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	writeJSON(t, filepath.Join(schemaDir, "ThreadGoal.json"), map[string]any{
		"title": "ThreadGoal",
		"type":  "object",
		"properties": map[string]any{
			"threadId": map[string]any{"type": "string"},
		},
	})
	writeJSON(t, filepath.Join(schemaDir, "CodexErrorInfo.json"), map[string]any{
		"title": "CodexErrorInfo",
		"anyOf": []map[string]any{
			{"type": "string"},
			{"type": "object"},
		},
	})
	writeJSON(t, filepath.Join(schemaDir, "Foo.json"), map[string]any{
		"title": "Foo",
		"type":  "object",
		"properties": map[string]any{
			"name": map[string]any{"type": "string"},
		},
	})

	if err := generateProtocolTypes(schemaDir, root, testCodexCommit, testCodexVersion); err != nil {
		t.Fatalf("generateProtocolTypes error: %v", err)
	}
	typesData, err := os.ReadFile(filepath.Join(root, "protocol", "types_gen.go"))
	if err != nil {
		t.Fatalf("read generated protocol file: %v", err)
	}
	if strings.Contains(string(typesData), "type ThreadGoal ") {
		t.Fatalf("expected manual ThreadGoal to be skipped, got %s", typesData)
	}
	if strings.Contains(string(typesData), "type CodexErrorInfo ") {
		t.Fatalf("expected lossless manual CodexErrorInfo to be skipped, got %s", typesData)
	}
	if !strings.Contains(string(typesData), "type SanitizedFooJSON ") {
		t.Fatalf("expected non-manual Foo to be generated, got %s", typesData)
	}
}

func TestFilterManualTypeDeclarations(t *testing.T) {
	src := []byte(`package protocol

type ThreadGoal struct {
	ThreadID string ` + "`json:\"threadId\"`" + `
}

type Foo struct {
	Name string ` + "`json:\"name\"`" + `
}
`)
	got := string(filterManualTypeDeclarations(src, map[string]struct{}{"ThreadGoal": {}}))
	if strings.Contains(got, "type ThreadGoal ") {
		t.Fatalf("expected ThreadGoal declaration to be removed, got %s", got)
	}
	if !strings.Contains(got, "type Foo ") {
		t.Fatalf("expected Foo declaration to remain, got %s", got)
	}
}

func TestFilterManualTypeDeclarationsRemovesAttachedDocumentation(t *testing.T) {
	source := []byte(`package protocol

// Unattached context remains.

// CodexErrorInfo describes the filtered declaration.
//
// Its upstream description must not become orphaned.
type CodexErrorInfo interface{}

// Kept describes the generated declaration.
type Kept string
`)
	got := string(filterManualTypeDeclarations(source, map[string]struct{}{"CodexErrorInfo": {}}))
	for _, removed := range []string{"CodexErrorInfo", "upstream description"} {
		if strings.Contains(got, removed) {
			t.Errorf("filtered declaration left %q behind:\n%s", removed, got)
		}
	}
	for _, kept := range []string{"// Unattached context remains.", "// Kept describes the generated declaration.", "type Kept string"} {
		if !strings.Contains(got, kept) {
			t.Errorf("removed unrelated %q:\n%s", kept, got)
		}
	}
}

func TestGenerateProtocolTypesSkipsProtocolSchemas(t *testing.T) {
	approveEmptyOpaqueInventory(t)
	root := t.TempDir()
	schemaDir := filepath.Join(root, "schemas")
	if err := os.MkdirAll(schemaDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	for _, name := range []string{schemaBundleFile, "JSONRPCRequest.json"} {
		if err := os.WriteFile(filepath.Join(schemaDir, name), []byte("{bad"), 0o644); err != nil {
			t.Fatalf("write skipped schema: %v", err)
		}
	}

	if err := generateProtocolTypes(schemaDir, root, testCodexCommit, testCodexVersion); err != nil {
		t.Fatalf("generateProtocolTypes error: %v", err)
	}
}

func approveEmptyOpaqueInventory(t *testing.T) {
	t.Helper()
	originalDigest := approvedOpaqueInterfaceInventorySHA256
	approvedOpaqueInterfaceInventorySHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	t.Cleanup(func() { approvedOpaqueInterfaceInventorySHA256 = originalDigest })
}

func TestGenerateProtocolTypesInvalidSchema(t *testing.T) {
	root := t.TempDir()
	schemaDir := filepath.Join(root, "schemas")
	if err := os.MkdirAll(schemaDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(schemaDir, "Bad.json"), []byte("{bad"), 0o644); err != nil {
		t.Fatalf("write bad schema: %v", err)
	}

	if err := generateProtocolTypes(schemaDir, root, testCodexCommit, testCodexVersion); err == nil {
		t.Fatalf("expected invalid schema error")
	}
}

func TestGenerateRPCStubs(t *testing.T) {
	root := t.TempDir()
	schemaDir := filepath.Join(root, "schemas")
	if err := os.MkdirAll(schemaDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	writeJSON(t, filepath.Join(schemaDir, "PingResponse.json"), map[string]any{
		"title": "PingResponse",
		"type":  "object",
	})
	writeJSON(t, filepath.Join(schemaDir, "ClientRequest.json"), map[string]any{
		"oneOf": []map[string]any{
			{
				"properties": map[string]any{
					"method": map[string]any{"enum": []string{"ping"}},
					"params": map[string]any{"type": "null"},
				},
			},
		},
	})
	writeJSON(t, filepath.Join(schemaDir, "ServerRequest.json"), map[string]any{
		"oneOf": []map[string]any{
			{
				"properties": map[string]any{
					"method": map[string]any{"enum": []string{"ping"}},
					"params": map[string]any{"type": "null"},
				},
			},
		},
	})
	writeJSON(t, filepath.Join(schemaDir, "ServerNotification.json"), map[string]any{
		"oneOf": []map[string]any{
			{
				"properties": map[string]any{
					"method": map[string]any{"enum": []string{"pong"}},
					"params": map[string]any{"type": "null"},
				},
			},
		},
	})

	if err := generateRPCStubs(schemaDir, root, testCodexCommit); err != nil {
		t.Fatalf("generateRPCStubs error: %v", err)
	}
	if !exists(filepath.Join(root, "rpc", "client_requests_gen.go")) {
		t.Fatalf("expected client_requests_gen.go output")
	}
	if !exists(filepath.Join(root, "rpc", "notifications_gen.go")) {
		t.Fatalf("expected notifications_gen.go output")
	}
	rpcData, err := os.ReadFile(filepath.Join(root, "rpc", "client_requests_gen.go"))
	if err != nil {
		t.Fatalf("read generated rpc file: %v", err)
	}
	if !strings.Contains(string(rpcData), "Source codex commit: "+testCodexCommit) {
		t.Fatalf("expected codex commit header in rpc output")
	}
}

func TestParseWorkspacePackageVersion(t *testing.T) {
	contents := `
[package]
version = "0.1.0"

[workspace.package]
name = "codex"
version = "0.139.0"
`
	if got := parseWorkspacePackageVersion(contents); got != "0.139.0" {
		t.Fatalf("unexpected version: %q", got)
	}
}

func TestGenerateRPCStubsErrors(t *testing.T) {
	root := t.TempDir()
	if err := generateRPCStubs(filepath.Join(root, "missing"), root, testCodexCommit); err == nil {
		t.Fatalf("expected missing schema dir error")
	}

	schemaDir := filepath.Join(root, "schemas")
	if err := os.MkdirAll(schemaDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	writeJSON(t, filepath.Join(schemaDir, "ClientRequest.json"), map[string]any{
		"oneOf": []map[string]any{
			{"properties": map[string]any{
				"method": map[string]any{"enum": []string{"missing/response"}},
				"params": map[string]any{"type": "null"},
			}},
		},
	})
	writeJSON(t, filepath.Join(schemaDir, "ServerRequest.json"), map[string]any{"oneOf": []map[string]any{}})
	writeJSON(t, filepath.Join(schemaDir, "ServerNotification.json"), map[string]any{"oneOf": []map[string]any{}})
	if err := generateRPCStubs(schemaDir, root, testCodexCommit); err == nil || !strings.Contains(err.Error(), "unable to resolve response type") {
		t.Fatalf("expected unresolved response type error, got %v", err)
	}
}

func TestExportSchemasError(t *testing.T) {
	dir := t.TempDir()
	if err := exportSchemas(dir, filepath.Join(dir, "out")); err == nil {
		t.Fatalf("expected exportSchemas error")
	}
}

func TestSchemaExportCommandUsesCodexCLI(t *testing.T) {
	codexRoot := t.TempDir()
	codexRSRoot := filepath.Join(codexRoot, "codex-rs")
	if err := os.MkdirAll(filepath.Join(codexRSRoot, "cli"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(codexRSRoot, "cli", "Cargo.toml"), []byte("[package]\nname = \"codex-cli\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(t.TempDir(), "schemas")

	cmd, err := schemaExportCommand(codexRoot, outDir)
	if err != nil {
		t.Fatalf("schemaExportCommand error: %v", err)
	}
	wantArgs := []string{
		"cargo", "run", "-p", "codex-cli", "--bin", "codex", "--",
		"app-server", "generate-json-schema", "--out", outDir,
	}
	if !reflect.DeepEqual(cmd.Args, wantArgs) {
		t.Fatalf("schema exporter args = %#v, want %#v", cmd.Args, wantArgs)
	}
	if cmd.Dir != codexRSRoot {
		t.Fatalf("schema exporter dir = %q, want %q", cmd.Dir, codexRSRoot)
	}
}

func writeJSON(t *testing.T, path string, payload any) {
	t.Helper()
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
}

func withGitCombinedOutput(t *testing.T, fn func(args ...string) ([]byte, error)) {
	t.Helper()
	original := gitCombinedOutput
	gitCombinedOutput = fn
	t.Cleanup(func() {
		gitCombinedOutput = original
	})
}

func TestInlineOnlyLegacyRPCForwards(t *testing.T) {
	source := string(renderClientRequests([]rpcMethod{
		{Method: "account/gatewayOAuth/login", ParamsType: "*GatewayOAuthLoginParams", ResponseType: "GatewayOAuthLoginResponse"},
		{Method: "config/mcpServer/reload", ResponseType: "MCPServerRefreshResponse"},
	}, testCodexCommit))
	for _, name := range []string{"AccountGatewayOauthLogin", "AccountGatewayOauthLoginWithParams", "ConfigMcpServerReload"} {
		if !strings.Contains(source, "//go:fix inline\nfunc (c *Client) "+name+"(") {
			t.Errorf("missing inline directive for %s", name)
		}
	}
	if strings.Count(source, "//go:fix inline") != 3 {
		t.Error("unexpected number of RPC directives")
	}
}
