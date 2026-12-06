package protocol

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func FuzzProtocolDecode(f *testing.F) {
	const (
		approval uint8 = iota
		userInput
		toolArguments
	)
	for _, seed := range []string{
		`"accept"`,
		`{"acceptWithExecpolicyAmendment":{"execpolicy_amendment":["printf"]}}`,
		`{"acceptWithExecpolicyAmendment":{"execpolicyAmendment":["printf"]}}`,
		`{"acceptWithExecpolicyAmendment":{}}`,
		`{"acceptWithExecpolicyAmendment":{"execpolicy_amendment":null,"execpolicyAmendment":["printf"]}}`,
		`{"applyNetworkPolicyAmendment":{"network_policy_amendment":{"action":"allow","host":"example.com"}}}`,
		`{"applyNetworkPolicyAmendment":{"networkPolicyAmendment":{"action":"allow","host":"example.com"}}}`,
		`"applyNetworkPolicyAmendment"`,
		`{"accept":{}}`,
		`{"futureDecision":{"value":1}}`,
		`"futureDecision"`,
	} {
		f.Add(approval, []byte(seed))
	}
	for _, seed := range []string{
		`{"type":"text","text":"hello"}`,
		`{"type":"text"}`,
		`{"type":"futureInput","payload":{"x":1}}`,
		`{"type":"futureInput","payload":{"x":9007199254740993,"y":1e400}}`,
		`{"type":null}`,
		`{"type":""}`,
		`{}`,
		`null`,
		`[]`,
	} {
		f.Add(userInput, []byte(seed))
	}
	for _, seed := range []string{
		`9007199254740993`,
		`{"nested":[{"value":9007199254740993}],"small":2}`,
		`{"nested":[-9007199254740993,1.234567890123456789,1e400]}`,
		`null`,
		`[`,
	} {
		f.Add(toolArguments, []byte(seed))
	}
	f.Fuzz(func(t *testing.T, target uint8, data []byte) {
		switch target % 3 {
		case approval:
			fuzzApprovalDecision(t, data)
		case userInput:
			fuzzUserInput(t, data)
		case toolArguments:
			fuzzToolArguments(t, data)
		}
	})
}

func fuzzApprovalDecision(t *testing.T, data []byte) {
	t.Helper()
	var decision CommandExecutionApprovalDecision
	err := json.Unmarshal(data, &decision)
	kind, known, valid := fuzzApprovalShape(data)
	if (err == nil) != valid {
		t.Fatalf("approval decision error = %v, want valid = %t", err, valid)
	}
	if !valid {
		return
	}
	if decision.Kind() != kind || decision.IsKnown() != known {
		t.Fatalf("approval decision = (%q, %t), want (%q, %t)", decision.Kind(), decision.IsKnown(), kind, known)
	}
	fuzzPreservedJSON(t, decision, decision.RawJSON(), data)
}

func fuzzApprovalShape(data []byte) (kind CommandExecutionApprovalDecisionKind, known, valid bool) {
	if !json.Valid(data) {
		return "", false, false
	}
	var shape any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if decoder.Decode(&shape) != nil {
		return "", false, false
	}
	switch shape := shape.(type) {
	case nil:
		return "", false, true
	case string:
		kind = CommandExecutionApprovalDecisionKind(shape)
		return kind, isSimpleCommandExecutionApprovalDecisionKind(kind), !isStructuredCommandExecutionApprovalDecisionKind(kind)
	case map[string]any:
		if len(shape) != 1 {
			return "", false, false
		}
		for name, body := range shape {
			kind = CommandExecutionApprovalDecisionKind(name)
			switch kind {
			case CommandExecutionApprovalDecisionKindAcceptWithExecpolicyAmendment:
				return kind, true, fuzzHasAmendment(body, "execpolicy_amendment", "execpolicyAmendment")
			case CommandExecutionApprovalDecisionKindApplyNetworkPolicyAmendment:
				return kind, true, fuzzHasAmendment(body, "network_policy_amendment", "networkPolicyAmendment")
			default:
				return kind, false, !isSimpleCommandExecutionApprovalDecisionKind(kind)
			}
		}
	}
	return "", false, false
}

func fuzzHasAmendment(body any, field, alias string) bool {
	object, ok := body.(map[string]any)
	if !ok {
		return false
	}
	if value, present := object[field]; present {
		return value != nil
	}
	return object[alias] != nil
}

func fuzzUserInput(t *testing.T, data []byte) {
	t.Helper()
	var input UserInput
	err := json.Unmarshal(data, &input)
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) && json.Valid(data) {
		if err != nil || input.Kind() != "" || input.IsKnown() || input.RawJSON() != nil {
			t.Fatalf("null user input decoded as %#v, error %v", input, err)
		}
		return
	}
	var object map[string]json.RawMessage
	var kind UserInputKind
	if json.Unmarshal(data, &object) != nil || json.Unmarshal(object["type"], &kind) != nil || kind == "" {
		if err == nil {
			t.Fatal("accepted a user input without a valid discriminator")
		}
		return
	}
	known := (UserInput{kind: kind}).IsKnown()
	if err != nil {
		if !known {
			t.Fatalf("rejected unknown user input %q: %v", kind, err)
		}
		return
	}
	if input.Kind() != kind || input.IsKnown() != known {
		t.Fatalf("user input = (%q, %t), want (%q, %t)", input.Kind(), input.IsKnown(), kind, known)
	}
	fuzzPreservedJSON(t, input, input.RawJSON(), data)
}

func fuzzToolArguments(t *testing.T, data []byte) {
	t.Helper()
	wire := append(append([]byte(`{"arguments":`), data...), '}')
	var params DynamicToolCallParams
	err := json.Unmarshal(wire, &params)
	if !json.Valid(wire) {
		if err == nil {
			t.Fatal("accepted malformed tool arguments")
		}
		return
	}
	if !json.Valid(data) {
		return // A mutation can add fields to the enclosing object.
	}
	if err != nil {
		t.Fatalf("rejected valid tool arguments: %v", err)
	}
	var want any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&want); err != nil {
		t.Fatalf("decode reference arguments: %v", err)
	}
	if !reflect.DeepEqual(params.Arguments, want) {
		t.Fatalf("arguments = %#v, want %#v", params.Arguments, want)
	}
}

func fuzzPreservedJSON(t *testing.T, value json.Marshaler, raw json.RawMessage, data []byte) {
	t.Helper()
	if !bytes.Equal(raw, bytes.TrimSpace(data)) {
		t.Fatalf("preserved JSON = %s, want %s", raw, data)
	}
	want, err := json.Marshal(json.RawMessage(data))
	if err != nil {
		t.Fatalf("marshal original JSON: %v", err)
	}
	got, err := json.Marshal(value)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("marshaled JSON = %s, error = %v, want %s", got, err, want)
	}
}
