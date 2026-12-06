package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pmenglund/codex-sdk-go/protocol"
	"github.com/pmenglund/codex-sdk-go/rpc"
)

const replayThreadID = "thr_123"

func startTurnReplay(t *testing.T, turnID string, entries ...rpc.TranscriptEntry) (context.Context, *TurnHandle) {
	t.Helper()
	return startTurnReplayWithEarlyEvents(t, turnID, nil, entries...)
}

func startTurnReplayWithEarlyEvents(t *testing.T, turnID string, early []rpc.TranscriptEntry, entries ...rpc.TranscriptEntry) (context.Context, *TurnHandle) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	t.Cleanup(cancel)
	info := protocol.ClientInfo{Name: "turn-result-test", Version: "test"}
	start := turnStartTranscript(info, "hello", turnID)
	startResponse := start[len(start)-1]
	transcript := append(start[:len(start)-1], early...)
	transcript = append(transcript, startResponse)
	client, err := New(ctx, Options{
		Transport:  rpc.NewReplayTransport(append(transcript, entries...)),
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

func TestTurnHandleRoutesInterleavedTextDeltas(t *testing.T) {
	const method = "item/agentMessage/delta"
	const active = `{"threadId":"thr_123","turnId":"active","itemId":"msg","delta":"text"}`
	const malformed = `{"threadId":"thr_123","turnId":"active","itemId":"msg","delta":42}`
	var entries []rpc.TranscriptEntry
	for _, params := range []string{
		`{"threadId":"thr_123","turnId":"previous","itemId":"msg","delta":"stale"}`,
		active,
		`{"threadId":"thr_123","turnId":"active","turn":{"id":"previous"},"itemId":"msg","delta":"stale"}`,
		`{"threadId":"thr_123","turnId":"previous","delta":42}`,
		malformed,
	} {
		entries = append(entries, readLine(rpc.JSONRPCNotification{Method: method, Params: json.RawMessage(params)}))
	}
	ctx, handle := startTurnReplay(t, "active", entries...)
	for _, want := range []string{active, malformed} {
		n, err := handle.Next(ctx)
		if err != nil || n.Method != method || string(n.Raw) != want {
			t.Fatalf("Next = %s %s, %v; want %s", n.Method, n.Raw, err, want)
		}
	}
}

func TestTurnHandleBuffersOnlyItsThreadAndGlobalEvents(t *testing.T) {
	for _, test := range []struct{ name, threadID, turnID string }{
		{"different thread", "another-thread", "another-turn"},
		{"matching thread", replayThreadID, "active"},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const capacity = 64
				delta := readLine(rpc.JSONRPCNotification{
					Method: "item/agentMessage/delta",
					Params: mustRaw(map[string]string{
						"threadId": test.threadID, "turnId": test.turnID, "itemId": "item", "delta": "text",
					}),
				})
				early := make([]rpc.TranscriptEntry, capacity+1)
				for i := range early {
					early[i] = delta
				}
				followup := writeLine(rpc.JSONRPCNotification{Method: "test/afterTurn"})
				if test.threadID == replayThreadID {
					ctx, handle := startTurnReplayWithEarlyEvents(t, "active", early,
						writeLine(rpc.JSONRPCRequest{
							ID: rpc.NewIntRequestID(4), Method: "turn/interrupt",
							Params: mustRaw(protocol.TurnInterruptParams{ThreadID: replayThreadID, TurnID: "active"}),
						}),
						readLine(rpc.JSONRPCResponse{ID: rpc.NewIntRequestID(4), Result: json.RawMessage(`{}`)}),
						followup,
					)
					_, err := handle.Run(ctx)
					var overflow *rpc.NotificationOverflowError
					if !errors.As(err, &overflow) || overflow.Capacity != capacity {
						t.Fatalf("Run error = %v, want overflow with capacity %d", err, capacity)
					}
					if err := handle.client.Notify(ctx, "test/afterTurn", nil); err != nil {
						t.Fatalf("expected the matching interrupt before the follow-up write: %v", err)
					}
					return
				}

				early = append(early,
					readTurnItem("active", `{"type":"agentMessage","id":"early","text":"early answer"}`),
					readLine(rpc.JSONRPCNotification{
						Method: "mcpServer/oauthLogin/completed",
						Params: json.RawMessage(`{"threadId":"another-thread","name":"other-server","success":false,"error":"login failed"}`),
					}),
					readLine(rpc.JSONRPCNotification{
						Method: "mcpServer/oauthLogin/completed",
						Params: json.RawMessage(`{"threadId":"thr_123","name":"active-server","success":false,"error":"login failed"}`),
					}),
				)
				ctx, handle := startTurnReplayWithEarlyEvents(t, "active", early,
					readLine(rpc.JSONRPCNotification{
						Method: "turn/completed",
						Params: json.RawMessage(`{"threadId":"another-thread","turn":{"id":"another-turn","items":42}}`),
					}),
					readLine(rpc.JSONRPCNotification{Method: "account/updated"}),
					readTurnEvent("turn/completed", "active", "completed"),
					followup,
				)
				result, err := handle.Run(ctx)
				if err != nil {
					t.Fatalf("another thread's traffic affected the active turn: %v", err)
				}
				if result.TurnID != "active" || result.FinalResponse != "early answer" || len(result.Items) != 1 {
					t.Fatalf("lost the early active item: %#v", result)
				}
				wantMethods := []string{"item/completed", "mcpServer/oauthLogin/completed", "account/updated", "turn/completed"}
				if len(result.Notifications) != len(wantMethods) {
					t.Fatalf("received %d notifications, want %d", len(result.Notifications), len(wantMethods))
				}
				for i, method := range wantMethods {
					if got := result.Notifications[i].Method; got != method {
						t.Errorf("notification %d = %q, want %q", i, got, method)
					}
				}
				login, ok := result.Notifications[1].Params.(protocol.MCPServerOAuthLoginCompletedNotification)
				if !ok || login.Name != "active-server" || login.Error == nil || *login.Error != "login failed" {
					t.Fatalf("expected active thread's typed login failure, got %#v", result.Notifications[1])
				}
				if err := handle.client.Notify(ctx, "test/afterTurn", nil); err != nil {
					t.Fatalf("unexpected write before the follow-up: %v", err)
				}
			})
		})
	}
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
				ctx, handle := startTurnReplayWithEarlyEvents(t, "active", []rpc.TranscriptEntry{
					readTurnEvent("turn/completed", "previous", "completed"),
				},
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

func TestTurnHandleLearnsIDFromMatchingStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, handle := startTurnReplay(t, "",
			readLine(rpc.JSONRPCNotification{Method: "turn/started", Params: json.RawMessage(`{"threadId":"elsewhere","turn":{"id":"other","status":"inProgress"}}`)}),
			readTurnItem("previous", `{"type":"agentMessage","id":"old","text":"stale"}`),
			readTurnEvent("turn/completed", "previous", "completed"),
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
		{"in progress", `{"threadId":"thr_123","turn":{"id":"active","status":"inProgress"}}`},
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

func TestStreamingAndBlockingTurnOutcomes(t *testing.T) {
	for _, tc := range []struct {
		name, method, params string
		failed               bool
	}{
		{"completed", "turn/completed", `{"turn":{"id":"active","status":"completed"}}`, false},
		{"interrupted", "turn/completed", `{"turn":{"id":"active","status":"interrupted"}}`, false},
		{"failed", "turn/completed", `{"turn":{"id":"active","status":"failed"}}`, true},
		{"terminal error", "error", `{"turnId":"active","willRetry":false,"error":{"message":"stopped"}}`, true},
		{"malformed", "turn/completed", `{"turn":{"id":"active","status":"inProgress"}}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries := []rpc.TranscriptEntry{
				readLine(rpc.JSONRPCNotification{Method: "error", Params: json.RawMessage(`{"turnId":"active","willRetry":true,"error":{"message":"retry"}}`)}),
				readLine(rpc.JSONRPCNotification{Method: tc.method, Params: json.RawMessage(tc.params)}),
			}
			ctx, h := startTurnReplay(t, "active", entries...)
			_, runErr := h.Run(ctx)
			ctx, h = startTurnReplay(t, "active", entries...)
			stream, err := h.Stream()
			if err != nil {
				t.Fatal(err)
			}
			defer stream.Close()
			for i := range entries {
				n, err := stream.Next(ctx)
				if err != nil {
					t.Fatal(err)
				}
				done, err := TurnOutcome(n)
				if done != (i == 1) {
					t.Fatalf("event %d: done=%t", i, done)
				}
				if i == 0 && err != nil {
					t.Fatal(err)
				}
				if i == 1 && ((err != nil) != tc.failed || errors.Is(err, ErrTurnFailed) != tc.failed || fmt.Sprint(err) != fmt.Sprint(runErr)) {
					t.Fatalf("stream %v, Run %v, want failed=%t", err, runErr, tc.failed)
				}
			}
		})
	}
}

func TestRunSummaryMatchesFullResult(t *testing.T) {
	for _, tc := range []struct {
		name, method, params string
		failed               bool
	}{
		{"completed", "turn/completed", `{"turn":{"id":"active","status":"completed","completedAt":20}}`, false},
		{"interrupted", "turn/completed", `{"turn":{"id":"active","status":"interrupted","completedAt":20}}`, false},
		{"failed", "turn/failed", `{"turn":{"id":"active","status":"failed","error":{"message":"stopped","additionalDetails":"details"}}}`, true},
		{"terminal error", "error", `{"turnId":"active","willRetry":false,"error":{"message":"stopped","additionalDetails":"details"}}`, true},
		{"malformed", "turn/completed", `{"turn":{"id":"active","items":42}}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries := []rpc.TranscriptEntry{
				readLine(rpc.JSONRPCNotification{Method: "turn/started", Params: json.RawMessage(`{"threadId":"thr_123","turn":{"id":"active","status":"inProgress","startedAt":10}}`)}),
				readLine(rpc.JSONRPCNotification{Method: "error", Params: json.RawMessage(`{"turnId":"active","willRetry":true,"error":{"message":"retry"}}`)}),
				readTurnItem("active", `{"type":"commandExecution","id":"cmd","command":"ls","cwd":"/tmp","commandActions":[],"status":"completed","aggregatedOutput":"output"}`),
				readTurnItem("active", `{"wrapped":{"type":"agentMessage","id":"final","text":"answer"}}`),
				readTurnItem("active", `{"type":"agentMessage","id":"comment","text":"comment","phase":"commentary"}`),
				readTurnItem("stale", `{"type":"agentMessage","id":"old","text":"old"}`),
				readTurnUsage("active", 17),
				readLine(rpc.JSONRPCNotification{Method: tc.method, Params: json.RawMessage(tc.params)}),
			}
			ctx, handle := startTurnReplay(t, "active", entries...)
			full, fullErr := handle.Run(ctx)
			ctx, handle = startTurnReplay(t, "active", entries...)
			summary, err := handle.RunSummary(ctx)
			if full == nil || summary == nil || len(full.Items) != 3 || len(full.Notifications) != 7 {
				t.Fatalf("missing result or history: Run error %v, RunSummary error %v", fullErr, err)
			}
			if summary.Notifications != nil || summary.Items != nil {
				t.Fatalf("summary retained %d notifications and %d items", len(summary.Notifications), len(summary.Items))
			}
			full.Notifications, full.Items = nil, nil
			if !reflect.DeepEqual(full, summary) || summary.FinalResponse != "answer" || summary.CreatedAt == nil || summary.CreatedAt.Unix() != 10 || summary.TokenUsage == nil || summary.TokenUsage.Total.TotalTokens != 17 {
				t.Fatalf("full = %+v, summary = %+v", full, summary)
			}
			if tc.failed {
				var turnErr *TurnError
				if !errors.As(err, &turnErr) || !errors.Is(err, ErrTurnFailed) || turnErr.Result != summary || !reflect.DeepEqual(fullErr, err) {
					t.Fatalf("full error = %#v, summary error = %#v", fullErr, err)
				}
			} else if err != nil || fullErr != nil || summary.CompletedAt == nil || summary.CompletedAt.Unix() != 20 {
				t.Fatalf("completion time = %v, errors = %v, %v", summary.CompletedAt, err, fullErr)
			}
		})
	}
}

func TestRunSummaryRejectsActiveStream(t *testing.T) {
	ctx, handle := startTurnReplay(t, "active", readTurnEvent("turn/completed", "active", "completed"))
	stream, err := handle.Stream()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := handle.RunSummary(ctx); !errors.Is(err, ErrTurnConsumptionMode) {
		t.Fatalf("RunSummary with active stream returned %v", err)
	}
	n, err := stream.Next(ctx)
	if err != nil || n.Method != "turn/completed" {
		t.Fatalf("active stream returned %q, %v", n.Method, err)
	}
}
