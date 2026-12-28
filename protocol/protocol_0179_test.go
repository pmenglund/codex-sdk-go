package protocol

import (
	"encoding/json"
	"testing"
)

func TestThreadItemsRevision(t *testing.T) {
	for _, tc := range []struct {
		payload string
		want    string
	}{
		{`{}`, ""},
		{`{"itemsRevision":null}`, ""},
		{`{"itemsRevision":""}`, `""`},
		{`{"itemsRevision":"rev:001"}`, `"rev:001"`},
	} {
		for _, response := range []any{&ThreadResumeResponse{}, &ThreadTurnsListResponse{}} {
			if err := json.Unmarshal([]byte(tc.payload), response); err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(response)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(data, &fields); err != nil {
				t.Fatal(err)
			}
			if got := string(fields["itemsRevision"]); got != tc.want {
				t.Errorf("%T round trip of %s yielded revision %q, want %q", response, tc.payload, got, tc.want)
			}
		}
	}
}

func TestWorkspaceAnnouncements(t *testing.T) {
	for _, payload := range []string{
		`{}`,
		`{"workspaceAnnouncements":[]}`,
		`{"workspaceAnnouncements":[{"buttonLabel":"OK","id":"b","message":"First","title":"News"},{"id":"a","message":"Second"}]}`,
	} {
		var requirements ConfigRequirements
		if err := json.Unmarshal([]byte(payload), &requirements); err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(requirements)
		if err != nil || string(encoded) != payload {
			t.Errorf("announcement round trip for %s = %s, %v", payload, encoded, err)
		}
	}
}

func TestTurnActivityRecords(t *testing.T) {
	for _, payload := range []string{
		`{"type":"command"}`,
		`{"type":"reasoning"}`,
		`{"type":"commentary"}`,
		`{"type":"agent","activity":{"type":"participant","threadId":"thread"}}`,
		`{"type":"fileEdits","files":[{"path":"main.go","added":null,"removed":null}]}`,
		`{"type":"generatedImage","status":"completed"}`,
		`{"type":"mcpToolCall","server":"s","tool":"t","providers":[],"hasExplicitResourceActivities":false,"resources":[]}`,
		`{"type":"toolCard","card":{"type":"page","pageId":"p","activity":"read"}}`,
	} {
		record, err := NewThreadTurnMetadataRecord(json.RawMessage(payload))
		if err != nil || !record.IsKnown() || string(record.RawJSON()) != payload {
			t.Errorf("decode %s = %q, known %v, %v", payload, record.Kind(), record.IsKnown(), err)
		}
	}
	for _, payload := range []string{
		`{"type":"agent"}`, `{"type":"fileEdits"}`, `{"type":"generatedImage"}`, `{"type":"toolCard"}`,
		`{"type":"mcpToolCall","server":"s","tool":"t","resources":[]}`,
	} {
		if _, err := NewThreadTurnMetadataRecord(json.RawMessage(payload)); err == nil {
			t.Errorf("accepted incomplete record %s", payload)
		}
	}
}

func TestTurnMetadataUnions(t *testing.T) {
	for _, tc := range []struct {
		value interface {
			json.Unmarshaler
			IsKnown() bool
		}
		payload string
		known   bool
	}{
		{&ThreadTurnAgentActivity{}, `{"type":"participant","threadId":"agent","receiverIndex":0}`, true},
		{&ThreadTurnToolCard{}, `{"type":"site","receipt":{}}`, true},
		{&ThreadTurnToolCard{}, `{"type":"site","receipt":{"schedule_suggestion":null}}`, true},
		{&ThreadTurnToolCard{}, `{"type":"createdTask","kind":"local"}`, true},
		{&ToolSurface{}, `{"kind":"browserUse","openTabs":[{"id":9007199254740993,"title":"Test","url":"https://example.org"}]}`, true},
		{&ToolSurface{}, `{"kind":"computerUse","app":{"kind":"appId","appId":"editor"}}`, true},
		{&ComputerUseApp{}, `{"kind":"appId","appId":"editor"}`, true},
		{&ComputerUseApp{}, `{"kind":"displayName","displayName":"Editor"}`, true},
		{&ThreadTurnToolCard{}, `{"type":"future","n":9007199254740993}`, false},
		{&ToolSurface{}, `{"kind":"future","n":9007199254740993}`, false},
		{&ConfiguredHookHandler{}, `{"type":"command","async":false,"command":"pwd","includeWorkspaceRoots":true}`, true},
		{&ConfiguredHookHandler{}, `{"type":"mcp_tool","server":"s","tool":"t","input":{},"includeWorkspaceRoots":false}`, true},
	} {
		if err := json.Unmarshal([]byte(tc.payload), tc.value); err != nil {
			t.Fatalf("decode %s: %v", tc.payload, err)
		}
		encoded, err := json.Marshal(tc.value)
		if err != nil || tc.value.IsKnown() != tc.known || string(encoded) != tc.payload {
			t.Errorf("%T round trip of %s = %s, known %v, %v", tc.value, tc.payload, encoded, tc.value.IsKnown(), err)
		}
	}
	for _, tc := range []struct {
		value   any
		payload string
	}{
		{&ThreadTurnAgentActivity{}, `{"type":"participant"}`},
		{&ThreadTurnToolCard{}, `{"type":"createdTask"}`},
		{&ToolSurface{}, `{"type":"browserUse"}`},
		{&ComputerUseApp{}, `{"kind":"appId"}`},
	} {
		if err := json.Unmarshal([]byte(tc.payload), tc.value); err == nil {
			t.Errorf("%T accepted %s", tc.value, tc.payload)
		}
	}
}

func TestGatewaySpendLimitError(t *testing.T) {
	var note ErrorNotification
	const payload = `{"threadId":"a","turnId":"b","willRetry":false,"error":{"codexErrorInfo":"gatewaySpendLimitExceeded","message":"Limit reached"}}`
	if err := json.Unmarshal([]byte(payload), &note); err != nil {
		t.Fatal(err)
	}
	if got := string(note.Error.CodexErrorInfo); got != `"gatewaySpendLimitExceeded"` {
		t.Errorf("gateway error = %s", got)
	}
}
