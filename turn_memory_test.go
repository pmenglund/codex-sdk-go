package codex

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/pmenglund/codex-sdk-go/rpc"
)

// BenchmarkTurnResultMemory measures allocations during replay and the heap
// retained by completed results. The queue can hold the entire transcript.
func BenchmarkTurnResultMemory(b *testing.B) {
	for _, workload := range []struct {
		name             string
		deltas, commands int
	}{
		{"100_deltas", 100, 0},
		{"10000_deltas", 10_000, 0},
		{"1_command_32KiB", 0, 1},
		{"32_commands_32KiB", 0, 32},
	} {
		entries := []rpc.TranscriptEntry{writeLine(rpc.JSONRPCNotification{Method: "test/begin"})}
		delta := readLine(rpc.JSONRPCNotification{Method: "item/agentMessage/delta", Params: mustRaw(map[string]string{"threadId": replayThreadID, "turnId": "active", "itemId": "message", "delta": "hello"})})
		for range workload.deltas {
			entries = append(entries, delta)
		}
		for i := range workload.commands {
			command := fmt.Sprintf(`{"type":"commandExecution","id":"cmd-%d","command":"example","cwd":"/tmp","commandActions":[],"status":"completed","aggregatedOutput":"%s"}`, i, strings.Repeat("x", 32<<10))
			entries = append(entries, readTurnItem("active", command))
		}
		entries = append(entries, readTurnItem("active", `{"type":"agentMessage","id":"message","text":"final"}`), readTurnEvent("turn/completed", "active", "completed"))
		for _, mode := range []struct {
			name string
			run  func(*TurnHandle, context.Context) (*TurnResult, error)
		}{
			{"full", (*TurnHandle).Run},
			{"summary", (*TurnHandle).RunSummary},
		} {
			b.Run(workload.name+"/"+mode.name, func(b *testing.B) {
				results := make([]*TurnResult, min(b.N, 8))
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					results[i%len(results)] = benchmarkTurnRun(b, entries, mode.run)
				}
				b.StopTimer()
				for _, result := range results {
					if result.FinalResponse != "final" || result.Status != "completed" {
						b.Fatal("incomplete turn result")
					}
					if mode.name == "full" && (len(result.Notifications) != len(entries)-1 || len(result.Items) != workload.commands+1) {
						b.Fatal("missing turn history")
					}
					if mode.name == "summary" && (result.Notifications != nil || result.Items != nil) {
						b.Fatal("summary retained history")
					}
				}
				held := liveHeapBytes()
				runtime.KeepAlive(results)
				clear(results)
				released := liveHeapBytes()
				runtime.KeepAlive(entries)
				b.ReportMetric(float64(int64(held)-int64(released))/float64(len(results)), "retained-B/result")
			})
		}
	}
}

func benchmarkTurnRun(b *testing.B, entries []rpc.TranscriptEntry, run func(*TurnHandle, context.Context) (*TurnResult, error)) *TurnResult {
	b.Helper()
	client := rpc.NewClient(rpc.NewReplayTransport(entries), rpc.ClientOptions{})
	defer client.Close()
	it := client.SubscribeThreadNotifications(replayThreadID, len(entries))
	handle := &TurnHandle{client: client, threadID: replayThreadID, turnID: "active", stream: &TurnStream{iter: it}}
	if err := client.Notify(b.Context(), "test/begin", nil); err != nil {
		b.Fatal(err)
	}
	result, err := run(handle, b.Context())
	if err != nil {
		b.Fatal(err)
	}
	return result
}

func liveHeapBytes() uint64 {
	// A second collection releases objects left in sync.Pool by the replay.
	runtime.GC()
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return stats.HeapAlloc
}
