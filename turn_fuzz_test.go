package codex

import (
	"encoding/json"
	"testing"

	"github.com/pmenglund/codex-sdk-go/rpc"
)

func FuzzTurnNotification(f *testing.F) {
	for _, seed := range []string{
		`{"threadId":"thr_1"}`,
		`{"threadId":"thr_1","turnId":"turn_1","turn":{"id":"turn_2"}}`,
		`{"threadId":"thr_1","turnId":"turn_1","item":{"type":"future"}}`,
		`{"threadId":"thr_1","turnId":"turn_1","turn":{"id":3}}`,
		`{"threadId":42,"turnId":"turn_1"}`,
		`{}`,
		`{"threadId":`,
	} {
		f.Add(uint8(0), []byte(seed))
	}
	for _, seed := range []string{
		`{"type":"agentMessage","text":"hello"}`,
		`{"agentMessage":{"type":"agentMessage","text":"inner","phase":"final_answer"}}`,
		`{"type":"agentMessage","text":"draft","phase":"analysis"}`,
		`{"type":"plan","text":"not final"}`,
		`{"agentMessage":{"type":"agentMessage","text":"inner"},"other":{}}`,
		`null`,
		`{`,
	} {
		f.Add(uint8(1), []byte(seed))
	}
	f.Fuzz(func(t *testing.T, mode uint8, data []byte) {
		if mode%2 == 0 {
			gotThread, gotTurn := notificationTurnIDs(rpc.Notification{Raw: data})
			var fields struct {
				ThreadID json.RawMessage `json:"threadId"`
				TurnID   json.RawMessage `json:"turnId"`
				Turn     json.RawMessage `json:"turn"`
			}
			if json.Unmarshal(data, &fields) != nil {
				return
			}
			var wantThread, wantTurn, nestedTurn string
			_ = json.Unmarshal(fields.ThreadID, &wantThread)
			_ = json.Unmarshal(fields.TurnID, &wantTurn)
			var turn struct {
				ID json.RawMessage `json:"id"`
			}
			if json.Unmarshal(fields.Turn, &turn) == nil {
				_ = json.Unmarshal(turn.ID, &nestedTurn)
			}
			if nestedTurn != "" {
				wantTurn = nestedTurn
			}
			if gotThread != wantThread || gotTurn != wantTurn {
				t.Fatalf("notification IDs = (%q, %q), want (%q, %q)", gotThread, gotTurn, wantThread, wantTurn)
			}
			return
		}
		gotText, gotOK := extractTextFromItemRaw(data)
		wantText, wantOK := fuzzFinalItemText(data)
		if gotText != wantText || gotOK != wantOK {
			t.Fatalf("final item text = (%q, %t), want (%q, %t)", gotText, gotOK, wantText, wantOK)
		}
	})
}

func fuzzFinalItemText(data []byte) (string, bool) {
	if text, ok := fuzzFinalItemFields(data); ok {
		return text, true
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil || fields == nil {
		return "", false
	}
	if len(fields) != 1 {
		return "", false
	}
	for _, inner := range fields {
		return fuzzFinalItemFields(inner)
	}
	return "", false
}

func fuzzFinalItemFields(data []byte) (string, bool) {
	var fields struct {
		Kind  json.RawMessage `json:"type"`
		Text  json.RawMessage `json:"text"`
		Phase json.RawMessage `json:"phase"`
	}
	if json.Unmarshal(data, &fields) != nil {
		return "", false
	}
	var kind, text, phase string
	if json.Unmarshal(fields.Kind, &kind) != nil || kind != "agentMessage" {
		return "", false
	}
	if json.Unmarshal(fields.Text, &text) != nil || text == "" {
		return "", false
	}
	if fields.Phase != nil && string(fields.Phase) != "null" {
		if json.Unmarshal(fields.Phase, &phase) != nil {
			return "", false
		}
		if phase != "final_answer" {
			return "", false
		}
	}
	return text, true
}
