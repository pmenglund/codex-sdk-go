package codex

import (
	"encoding/json"
	"testing"

	"github.com/pmenglund/codex-sdk-go/protocol"
	"github.com/pmenglund/codex-sdk-go/rpc"
)

func FuzzTurnNotification(f *testing.F) {
	for _, seed := range []string{
		`{"threadId":"thr_1"}`,
		`{"threadId":"thr_1","turnId":"turn_1","turn":{"id":"turn_2"}}`,
		`{"threadId":"thr_1","turnId":"turn_1","itemId":"m","delta":"{"}`,
		`{"threadId":"thr_1","turnId":"turn_1","item":{"type":"future"}}`,
		`{"threadId":"thr_1","turnId":"turn_1","turn":{"id":3}}`,
		`{"threadId":42,"turnId":"turn_1"}`,
		`{"threadId":3,"threadId":"thr_1","turnId":"turn_1"}`,
		`{"threadId":"thr_1","threadId":null,"turnId":"turn_1"}`,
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
		`{"type":3,"type":"agentMessage","text":"hello"}`,
		`{"type":"agentMessage","type":null,"text":"hello"}`,
		`null`,
		`{`,
	} {
		f.Add(uint8(1), []byte(seed))
	}
	f.Fuzz(func(t *testing.T, mode uint8, data []byte) {
		if mode%2 == 0 {
			gotThread, gotTurn := notificationTurnIDs(rpc.Notification{Raw: data})
			// Typed fields retain encoding/json's duplicate-key and null behavior.
			var fields struct {
				ThreadID string `json:"threadId"`
				TurnID   string `json:"turnId"`
				Turn     struct {
					ID string `json:"id"`
				} `json:"turn"`
			}
			if !json.Valid(data) {
				return
			}
			_ = json.Unmarshal(data, &fields)
			wantTurn := fields.TurnID
			if fields.Turn.ID != "" {
				wantTurn = fields.Turn.ID
			}
			if gotThread != fields.ThreadID || gotTurn != wantTurn {
				t.Fatalf("notification IDs = (%q, %q), want (%q, %q)", gotThread, gotTurn, fields.ThreadID, wantTurn)
			}
			var delta protocol.AgentMessageDeltaNotification
			if json.Unmarshal(data, &delta) == nil {
				thread, turn := notificationTurnIDs(rpc.Notification{Method: "item/agentMessage/delta", Params: delta, Raw: data})
				if thread != gotThread || turn != gotTurn {
					t.Fatalf("decoded delta IDs = (%q, %q), raw IDs = (%q, %q)", thread, turn, gotThread, gotTurn)
				}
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
	var item struct {
		Kind  string  `json:"type"`
		Text  string  `json:"text"`
		Phase *string `json:"phase"`
	}
	if json.Unmarshal(data, &item) != nil || item.Kind != "agentMessage" || item.Text == "" {
		return "", false
	}
	if item.Phase != nil && *item.Phase != "final_answer" {
		return "", false
	}
	return item.Text, true
}
