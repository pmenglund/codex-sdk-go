package protocol

import (
	"encoding/json"
	"testing"
)

func TestSampleTextDeltaPreservesRequestID(t *testing.T) {
	for _, id := range []string{`"sample"`, "-9223372036854775808", "9223372036854775807"} {
		payload := `{"delta":"","requestId":` + id + `}`
		var note ThreadSampleTextDeltaNotification
		if err := json.Unmarshal([]byte(payload), &note); err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(note)
		if err != nil || string(encoded) != payload {
			t.Fatalf("round trip = %s, %v", encoded, err)
		}
	}
	for _, payload := range []string{
		`{"delta":"a"}`, `{"delta":"a","requestId":null}`, `{"delta":"a","requestId":1.5}`,
		`{"delta":"a","requestId":9223372036854775808}`, `{"requestId":1}`,
		`{"requestId":1,"delta":null}`, `{"requestId":1,"delta":false}`,
	} {
		var note ThreadSampleTextDeltaNotification
		if err := json.Unmarshal([]byte(payload), &note); err == nil {
			t.Errorf("accepted %s", payload)
		}
	}
}

func TestConfigRequirementsAllowLocal(t *testing.T) {
	for _, payload := range []string{`{}`, `{"allowLocal":false}`, `{"allowLocal":true}`} {
		var requirements ConfigRequirements
		if err := json.Unmarshal([]byte(payload), &requirements); err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(requirements)
		if err != nil || string(encoded) != payload {
			t.Errorf("round trip for %s = %s, %v", payload, encoded, err)
		}
	}
}

func TestSampleTextDeltaServerNotificationUnion(t *testing.T) {
	const payload = `{"method":"thread/sample/textDelta","params":{"requestId":9223372036854775807,"delta":"text"}}`
	var note ServerNotification
	if err := json.Unmarshal([]byte(payload), &note); err != nil {
		t.Fatal(err)
	}
	if !note.IsKnown() || note.Kind() != ServerNotificationKindThreadSampleTextDelta {
		t.Fatalf("sample text delta kind = %q", note.Kind())
	}
	encoded, err := json.Marshal(note)
	if err != nil || string(encoded) != payload {
		t.Fatalf("notification round trip = %s, %v", encoded, err)
	}
	if err := json.Unmarshal([]byte(`{"method":"thread/sample/textDelta"}`), &note); err == nil {
		t.Fatal("accepted a sample text delta without params")
	}
}
