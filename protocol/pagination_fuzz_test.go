package protocol

import (
	"bytes"
	"encoding/json"
	"testing"
)

func FuzzThreadItemsListPagination(f *testing.F) {
	for _, seed := range []string{
		`"next"`,
		`{"type":"item","itemId":"item"}`,
		`{"type":"future","position":12}`,
		`{"type":"item"}`,
		`null`,
		`12`,
		`{`,
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		var cursor ThreadItemsListCursor
		cursorErr := json.Unmarshal(data, &cursor)
		validCursor := fuzzValidListCursor(data)
		if (cursorErr == nil) != validCursor {
			t.Fatalf("cursor error = %v, want valid = %t", cursorErr, validCursor)
		}
		if validCursor {
			encoded, err := json.Marshal(cursor)
			want, _ := json.Marshal(json.RawMessage(data))
			if err != nil || !bytes.Equal(encoded, want) {
				t.Fatalf("cursor round trip = %s, error %v, want %s", encoded, err, want)
			}
		}

		wire := append(append([]byte(`{"cursor":`), data...), []byte(`,"threadId":"thread","turnId":"turn"}`)...)
		var params ThreadItemsListParams
		err := json.Unmarshal(wire, &params)
		if !json.Valid(wire) || !json.Valid(data) {
			return
		}
		validParams := validCursor || bytes.Equal(bytes.TrimSpace(data), []byte("null"))
		if (err == nil) != validParams {
			t.Fatalf("pagination error = %v, want valid = %t", err, validParams)
		}
		if !validParams {
			return
		}
		encoded, err := json.Marshal(params)
		if err != nil {
			t.Fatalf("marshal pagination: %v", err)
		}
		var roundTrip ThreadItemsListParams
		if err := json.Unmarshal(encoded, &roundTrip); err != nil {
			t.Fatalf("redecode pagination: %v", err)
		}
		if params.ThreadID != "thread" || params.TurnID == nil || *params.TurnID != "turn" {
			t.Fatalf("pagination lost thread or turn ID: %#v", params)
		}
		if params.CursorAnchor != nil {
			if !bytes.Equal(params.CursorAnchor.RawJSON(), bytes.TrimSpace(data)) {
				t.Fatalf("anchor changed from %s to %s", data, params.CursorAnchor.RawJSON())
			}
		} else if params.Cursor != nil {
			var want string
			_ = json.Unmarshal(data, &want)
			if *params.Cursor != want {
				t.Fatalf("cursor changed from %q to %q", want, *params.Cursor)
			}
		}
	})
}

func fuzzValidListCursor(data []byte) bool {
	if !json.Valid(data) {
		return false
	}
	var text string
	if json.Unmarshal(data, &text) == nil && string(bytes.TrimSpace(data)) != "null" {
		return true
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil || fields == nil {
		return false
	}
	var kind string
	if json.Unmarshal(fields["type"], &kind) != nil || kind == "" {
		return false
	}
	if kind == "item" {
		_, present := fields["itemId"]
		return present
	}
	return true
}
