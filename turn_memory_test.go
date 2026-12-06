package codex

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/pmenglund/codex-sdk-go/rpc"
)

// BenchmarkTurnResultMemory measures a complete Run and the heap retained by
// its result. Size the replay queue for the transcript so scheduler timing does
// not turn a retention benchmark into an overflow test.
func BenchmarkTurnResultMemory(b *testing.B) {
	for _, deltas := range []int{100, 10_000} {
		b.Run(fmt.Sprintf("%d_deltas", deltas), func(b *testing.B) {
			entries := []rpc.TranscriptEntry{writeLine(rpc.JSONRPCNotification{Method: "test/begin"})}
			delta := readLine(rpc.JSONRPCNotification{Method: "item/agentMessage/delta", Params: mustRaw(map[string]string{"threadId": replayThreadID, "turnId": "active", "itemId": "message", "delta": "hello"})})
			for range deltas {
				entries = append(entries, delta)
			}
			entries = append(entries, readTurnItem("active", `{"type":"agentMessage","id":"message","text":"final"}`), readTurnEvent("turn/completed", "active", "completed"))
			var result *TurnResult
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				result = benchmarkTurnRun(b, entries)
			}
			b.StopTimer()
			if result.FinalResponse != "final" || len(result.Notifications) != deltas+2 {
				b.Fatal("incomplete turn result")
			}
			held := liveHeapBytes()
			runtime.KeepAlive(result)
			released := liveHeapBytes()
			runtime.KeepAlive(entries)
			b.ReportMetric(float64(int64(held)-int64(released)), "retained-B/result")
		})
	}
}

func benchmarkTurnRun(b *testing.B, entries []rpc.TranscriptEntry) *TurnResult {
	b.Helper()
	client := rpc.NewClient(rpc.NewReplayTransport(entries), rpc.ClientOptions{})
	defer client.Close()
	it := client.SubscribeThreadNotifications(replayThreadID, len(entries))
	handle := &TurnHandle{client: client, threadID: replayThreadID, turnID: "active", stream: &TurnStream{iter: it}}
	if err := client.Notify(b.Context(), "test/begin", nil); err != nil {
		b.Fatal(err)
	}
	result, err := handle.Run(b.Context())
	if err != nil {
		b.Fatal(err)
	}
	return result
}

func liveHeapBytes() uint64 {
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return stats.HeapAlloc
}
