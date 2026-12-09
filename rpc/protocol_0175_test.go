package rpc

import (
	"encoding/json"
	"testing"

	"github.com/pmenglund/codex-sdk-go/protocol"
)

func TestSampleTextDeltaNotification(t *testing.T) {
	const payload = `{"delta":"part","requestId":9007199254740993}`
	note, err := parseServerNotification("thread/sample/textDelta", json.RawMessage(payload))
	if err != nil {
		t.Fatal(err)
	}
	delta, ok := note.Params.(protocol.ThreadSampleTextDeltaNotification)
	if !ok || delta.Delta != "part" || string(delta.RequestID) != "9007199254740993" || string(note.Raw) != payload {
		t.Fatalf("sample text delta = %#v", note)
	}
}

func TestThreadScopedRateLimits(t *testing.T) {
	transport := newScriptedTransport()
	client := NewClient(transport, ClientOptions{})
	defer client.Close()
	const old = `{"rateLimits":{"individualLimit":{"used":"1","limit":"10","remainingPercent":90,"resetsAt":1}}}`
	transport.enqueueResult(json.RawMessage(old))
	legacy, err := client.AccountRateLimitsRead(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if limit := legacy.RateLimits.IndividualLimit; limit == nil || limit.Unit != nil || limit.Limit != "10" {
		t.Fatalf("legacy spend limit = %#v", limit)
	}

	const current = `{"rateLimits":{"individualLimit":{"used":"0.123456789123456789","limit":"unlimited","unit":"usd","remainingPercent":100,"resetsAt":1}}}`
	transport.enqueueResult(json.RawMessage(current))
	thread := "thread-1"
	response, err := client.AccountRateLimitsReadWithParams(t.Context(), &protocol.GetAccountRateLimitsParams{ThreadID: &thread})
	if err != nil {
		t.Fatal(err)
	}
	limit := response.RateLimits.IndividualLimit
	if limit == nil || limit.Unit == nil || *limit.Unit != protocol.SpendControlUnitUsd || limit.Used != "0.123456789123456789" || limit.Limit != "unlimited" {
		t.Fatalf("provider spend limit = %#v", limit)
	}
	requests := transport.writtenRequests()
	if len(requests) != 2 || requests[0].Method != "account/rateLimits/read" || len(requests[0].Params) != 0 ||
		requests[1].Method != "account/rateLimits/read" || string(requests[1].Params) != `{"threadId":"thread-1"}` {
		t.Fatalf("rate-limit requests = %#v", requests)
	}
}
