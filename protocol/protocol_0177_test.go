package protocol

import (
	"encoding/json"
	"testing"
)

func TestThreadTurnsListClientTurnID(t *testing.T) {
	const payload = `{"data":[{"id":"one","items":[],"status":"completed","clientTurnId":"client-1"},{"id":"two","items":[],"status":"completed"}]}`
	var page ThreadTurnsListResponse
	if err := json.Unmarshal([]byte(payload), &page); err != nil {
		t.Fatal(err)
	}
	var turns []Turn = page.Data
	if len(turns) != 2 || turns[0].ClientTurnID == nil || *turns[0].ClientTurnID != "client-1" || turns[1].ClientTurnID != nil {
		t.Fatalf("unexpected turns: %+v", turns)
	}
	encoded, err := json.Marshal(page)
	if err != nil || string(encoded) != payload {
		t.Fatalf("list round trip = %s, %v", encoded, err)
	}
}

func TestConfigRequirementsAllowedModelProviders(t *testing.T) {
	for _, payload := range []string{`{}`, `{"allowedModelProviders":[]}`, `{"allowedModelProviders":["openai"]}`} {
		var requirements ConfigRequirements
		if err := json.Unmarshal([]byte(payload), &requirements); err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(requirements)
		if err != nil || string(encoded) != payload {
			t.Errorf("provider policy round trip for %s = %s, %v", payload, encoded, err)
		}
	}
}

func TestMCPServerStatusEndpoint(t *testing.T) {
	const endpoint = "https://example.org/mcp?region=eu"
	var status MCPServerStatus
	if err := json.Unmarshal([]byte(`{"httpOrigin":"https://example.org","httpUrl":"`+endpoint+`"}`), &status); err != nil {
		t.Fatal(err)
	}
	if status.HTTPURL == nil || *status.HTTPURL != endpoint || status.HTTPOrigin == nil || *status.HTTPOrigin != "https://example.org" {
		t.Fatalf("unexpected URL or origin: %+v", status)
	}
}

func TestThreadTurnMetadataRecord(t *testing.T) {
	for _, tc := range []struct {
		payload string
		kind    ThreadTurnMetadataRecordKind
		known   bool
	}{
		{`{"type":"attachment","path":"file.txt"}`, ThreadTurnMetadataRecordKindAttachment, true},
		{`{"type":"steer","contentIndex":0,"input":{"type":"text","text":"hello"}}`, ThreadTurnMetadataRecordKindSteer, true},
		{`{"type":"steerInlineImage","contentIndex":0}`, ThreadTurnMetadataRecordKindSteerInlineImage, true},
		{`{"type":"webSearch","links":[],"queries":[]}`, ThreadTurnMetadataRecordKindWebSearch, true},
		{`{"type":"future","n":9007199254740993}`, "future", false},
	} {
		record, err := NewThreadTurnMetadataRecord(json.RawMessage(tc.payload))
		if err != nil || record.Kind() != tc.kind || record.IsKnown() != tc.known {
			t.Errorf("decode %s = %q, known %v, %v", tc.payload, record.Kind(), record.IsKnown(), err)
		}
		encoded, err := json.Marshal(record)
		if err != nil || string(encoded) != tc.payload {
			t.Errorf("metadata round trip for %s = %s, %v", tc.payload, encoded, err)
		}
	}
	for _, payload := range []string{
		`{"type":"attachment"}`, `{"type":"steer","contentIndex":0}`,
		`{"type":"steerInlineImage"}`, `{"type":"webSearch","queries":[]}`,
	} {
		var record ThreadTurnMetadataRecord
		if err := json.Unmarshal([]byte(payload), &record); err == nil {
			t.Errorf("accepted incomplete metadata %s", payload)
		}
	}
}
