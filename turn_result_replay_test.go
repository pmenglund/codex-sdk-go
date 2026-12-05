package codex

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pmenglund/codex-sdk-go/protocol"
	"github.com/pmenglund/codex-sdk-go/rpc"
)

const replayThreadID = "thr_123"

func startTurnReplay(t *testing.T, turnID string, entries ...rpc.TranscriptEntry) (context.Context, *TurnHandle) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	t.Cleanup(cancel)
	info := protocol.ClientInfo{Name: "turn-result-test", Version: "test"}
	client, err := New(ctx, Options{
		Transport:  rpc.NewReplayTransport(append(turnStartTranscript(info, "hello", turnID), entries...)),
		ClientInfo: info,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	thread, err := client.StartThread(ctx, ThreadStartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	handle, err := thread.StartTurn(ctx, []Input{TextInput("hello")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(handle.Close)
	return ctx, handle
}

func readTurnEvent(method, turnID, status string) rpc.TranscriptEntry {
	return readLine(rpc.JSONRPCNotification{
		Method: method, Params: mustRaw(map[string]any{"threadId": replayThreadID, "turn": turnPayload(turnID, status)}),
	})
}

func readTurnItem(turnID, item string) rpc.TranscriptEntry {
	return readLine(rpc.JSONRPCNotification{
		Method: "item/completed", Params: mustRaw(map[string]any{
			"threadId": replayThreadID, "turnId": turnID, "completedAtMs": 1, "item": json.RawMessage(item),
		}),
	})
}

func readTurnUsage(turnID string, total int) rpc.TranscriptEntry {
	breakdown := tokenUsageBreakdown(total, 0, total)
	return readLine(rpc.JSONRPCNotification{
		Method: "thread/tokenUsage/updated", Params: mustRaw(map[string]any{
			"threadId": replayThreadID, "turnId": turnID, "tokenUsage": map[string]any{"last": breakdown, "total": breakdown},
		}),
	})
}

func TestTurnHandleRunIgnoresStaleSameThreadEvents(t *testing.T) {
	for _, terminal := range []struct{ method, status string }{
		{"turn/completed", "completed"},
		{"turn/failed", "failed"},
		{"error", "failed"},
	} {
		t.Run(terminal.method, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const activeItem = `{"type":"agentMessage","id":"active","text":"active answer"}`
				staleTerminal := readTurnEvent(terminal.method, "previous", terminal.status)
				if terminal.method == "error" {
					staleTerminal = readLine(rpc.JSONRPCNotification{
						Method: "error", Params: json.RawMessage(`{"threadId":"thr_123","turnId":"previous","willRetry":false,"error":{"message":"previous error"}}`),
					})
				}
				ctx, handle := startTurnReplay(t, "active",
					readTurnItem("active", activeItem),
					readTurnUsage("active", 17),
					readTurnItem("previous", `{"type":"agentMessage","id":"stale","text":"stale answer"}`),
					readTurnUsage("previous", 99),
					staleTerminal,
					readLine(rpc.JSONRPCNotification{Method: "account/updated"}),
					readTurnEvent("turn/completed", "active", "completed"),
				)
				result, err := handle.Run(ctx)
				if err != nil {
					t.Fatalf("active turn failed: %v", err)
				}
				if result.TurnID != "active" || result.Status != "completed" || result.FinalResponse != "active answer" {
					t.Fatalf("active result = turn %q, status %q, response %q", result.TurnID, result.Status, result.FinalResponse)
				}
				if len(result.Items) != 1 || string(result.Items[0]) != activeItem {
					t.Fatalf("collected items = %s, want only the active item", result.Items)
				}
				if result.TokenUsage == nil || result.TokenUsage.Total.TotalTokens != 17 {
					t.Fatalf("incorrect active usage: %#v", result.TokenUsage)
				}
				if len(result.Notifications) != 4 || result.Notifications[2].Method != "account/updated" {
					t.Fatalf("unexpected active notifications: %#v", result.Notifications)
				}
			})
		})
	}
}

func TestTurnHandleControlsKeepStartedID(t *testing.T) {
	for _, mode := range []string{"next", "stream"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, handle := startTurnReplay(t, "active",
					readTurnItem("previous", `{"type":"agentMessage","id":"old","text":"stale"}`),
					readLine(rpc.JSONRPCNotification{Method: "account/updated"}),
					writeLine(rpc.JSONRPCRequest{ID: rpc.NewIntRequestID(4), Method: "turn/steer", Params: mustRaw(map[string]any{
						"threadId": replayThreadID, "expectedTurnId": "active", "input": []Input{TextInput("more")},
					})}),
					readLine(rpc.JSONRPCResponse{ID: rpc.NewIntRequestID(4), Result: json.RawMessage(`{}`)}),
					writeLine(rpc.JSONRPCRequest{ID: rpc.NewIntRequestID(5), Method: "turn/interrupt", Params: mustRaw(map[string]any{
						"threadId": replayThreadID, "turnId": "active",
					})}),
					readLine(rpc.JSONRPCResponse{ID: rpc.NewIntRequestID(5), Result: json.RawMessage(`{}`)}),
				)
				next := handle.Next
				if mode == "stream" {
					stream, err := handle.Stream()
					if err != nil {
						t.Fatal(err)
					}
					next = stream.Next
				}
				note, err := next(ctx)
				if err != nil {
					t.Fatal(err)
				}
				if id := handle.ID(); id != "active" {
					t.Fatalf("handle ID after stale item = %q, want active", id)
				}
				if note.Method != "account/updated" {
					t.Fatalf("expected global event after filtering stale item, got %s", note.Method)
				}
				if _, err := handle.Steer(ctx, []Input{TextInput("more")}); err != nil {
					t.Fatalf("steer active turn: %v", err)
				}
				if _, err := handle.Interrupt(ctx); err != nil {
					t.Fatalf("interrupt active turn: %v", err)
				}
			})
		})
	}
}

func TestTurnHandleLearnsIDFromMatchingEvent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, handle := startTurnReplay(t, "",
			readLine(rpc.JSONRPCNotification{Method: "turn/started", Params: json.RawMessage(`{"threadId":"elsewhere","turn":{"id":"other","status":"inProgress"}}`)}),
			readLine(rpc.JSONRPCNotification{Method: "account/updated"}),
			readTurnEvent("turn/started", "active", "inProgress"),
			readTurnItem("previous", `{"type":"agentMessage","id":"old","text":"stale"}`),
			readTurnEvent("turn/completed", "active", "completed"),
		)
		if note, err := handle.Next(ctx); err != nil || note.Method != "account/updated" || handle.ID() != "" {
			t.Fatalf("global event = %s, ID = %q, error = %v", note.Method, handle.ID(), err)
		}
		if note, err := handle.Next(ctx); err != nil || note.Method != "turn/started" || handle.ID() != "active" {
			t.Fatalf("start event = %s, ID = %q, error = %v", note.Method, handle.ID(), err)
		}
		if note, err := handle.Next(ctx); err != nil || note.Method != "turn/completed" || handle.ID() != "active" {
			t.Fatalf("completion event = %s, ID = %q, error = %v", note.Method, handle.ID(), err)
		}
	})
}

func TestTurnRunFinalResponseUsesMessagePhase(t *testing.T) {
	const commentary = `{"type":"agentMessage","id":"comment","text":"comment","phase":"commentary"}`
	const partial = `{"type":"agentMessage","id":"partial","text":"partial","phase":"partial_answer"}`
	const final = `{"type":"agentMessage","id":"final","text":"final","phase":"final_answer"}`
	const legacy = `{"type":"agentMessage","id":"legacy","text":"legacy"}`
	const nullPhase = `{"type":"agentMessage","id":"legacy","text":"legacy","phase":null}`
	for _, test := range []struct {
		name  string
		items []string
		want  string
	}{
		{"commentary only", []string{commentary, `{"wrapped":` + commentary + `}`}, ""},
		{"commentary before final", []string{`{"wrapped":` + commentary + `}`, final}, "final"},
		{"commentary after final", []string{`{"wrapped":` + final + `}`, commentary}, "final"},
		{"partial before final", []string{partial, final}, "final"},
		{"partial after final", []string{final, partial}, "final"},
		{"partial only", []string{`{"wrapped":` + partial + `}`}, ""},
		{"legacy", []string{legacy}, "legacy"},
		{"null phase", []string{nullPhase}, "legacy"},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var entries []rpc.TranscriptEntry
				for _, item := range test.items {
					entries = append(entries, readTurnItem("active", item))
				}
				entries = append(entries, readTurnEvent("turn/completed", "active", "completed"))
				ctx, handle := startTurnReplay(t, "active", entries...)
				result, err := handle.Run(ctx)
				if err != nil {
					t.Fatal(err)
				}
				if result.FinalResponse != test.want {
					t.Errorf("final response = %q, want %q", result.FinalResponse, test.want)
				}
				if len(result.Items) != len(test.items) {
					t.Fatalf("collected %d items, want %d", len(result.Items), len(test.items))
				}
				for i, item := range result.Items {
					if string(item) != test.items[i] {
						t.Errorf("raw item %d = %s, want %s", i, item, test.items[i])
					}
				}
			})
		})
	}
}

func TestTurnRunRejectsMalformedCompletion(t *testing.T) {
	for _, test := range []struct{ name, params string }{
		{"undecodable turn", `{"threadId":"thr_123","turn":42}`},
		{"missing turn", `{"threadId":"thr_123"}`},
		{"null turn", `{"threadId":"thr_123","turn":null}`},
		{"missing status", `{"threadId":"thr_123","turn":{"id":"active"}}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const item = `{"type":"agentMessage","id":"received","text":"received"}`
				ctx, handle := startTurnReplay(t, "active",
					readTurnItem("active", item),
					readLine(rpc.JSONRPCNotification{Method: "turn/completed", Params: json.RawMessage(test.params)}),
				)
				result, err := handle.Run(ctx)
				var turnErr *TurnError
				if !errors.Is(err, ErrTurnFailed) || !errors.As(err, &turnErr) {
					t.Fatalf("malformed completion error = %v, want TurnError", err)
				}
				if result == nil || result != turnErr.Result || result.TurnID != "active" || len(result.Items) != 1 || string(result.Items[0]) != item {
					t.Fatalf("partial result was not preserved: %#v", result)
				}
				if turnErr.Method != "turn/completed" || string(turnErr.Raw) != test.params {
					t.Fatalf("completion error lost its payload: %#v", turnErr)
				}
			})
		})
	}
}

func TestTurnRunIgnoresUnrelatedMalformedCompletion(t *testing.T) {
	for _, test := range []struct{ name, params string }{
		{"other thread", `{"turn":42,"threadId":"elsewhere"}`},
		{"previous turn", `{"turn":{"items":42,"id":"previous","status":"completed"},"threadId":"thr_123"}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, handle := startTurnReplay(t, "active",
					readLine(rpc.JSONRPCNotification{Method: "turn/completed", Params: json.RawMessage(test.params)}),
					readTurnItem("active", `{"type":"agentMessage","id":"active","text":"final"}`),
					readTurnEvent("turn/completed", "active", "completed"),
				)
				result, err := handle.Run(ctx)
				if err != nil {
					t.Fatal(err)
				}
				if result.TurnID != "active" || result.FinalResponse != "final" || len(result.Notifications) != 2 {
					t.Fatalf("active result = turn %q, response %q, %d notifications", result.TurnID, result.FinalResponse, len(result.Notifications))
				}
			})
		})
	}
}
