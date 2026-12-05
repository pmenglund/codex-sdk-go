//go:build e2e

package e2e

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	codex "github.com/pmenglund/codex-sdk-go"
	"github.com/pmenglund/codex-sdk-go/protocol"
	"github.com/pmenglund/codex-sdk-go/test"
)

func TestRealCodexSynchronousCancellationInterrupts(t *testing.T) {
	providerStarted := make(chan struct{}, 1)
	client, ctx, stderr, _ := newMockProviderTestClient(t, nil, func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.WriteString(w, mockResponseCreated); err != nil {
			t.Errorf("start local model response: %v", err)
			return
		}
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Errorf("flush local model response: %v", err)
			return
		}
		select {
		case providerStarted <- struct{}{}:
		case <-r.Context().Done():
			return
		}
		// Hold the model stream open until the app-server cancels it.
		<-r.Context().Done()
	})
	thread := test.StartThread(t, client, ctx, stderr, t.TempDir())
	notifications := client.Client().SubscribeNotifications(0)
	defer notifications.Close()
	handle, err := thread.StartTurn(ctx, []codex.Input{codex.TextInput("Wait for the provider response.")}, nil)
	if err != nil {
		t.Fatalf("start cancellable turn: %v\nstderr:\n%s", err, stderr.String())
	}
	defer handle.Close()
	turnID := handle.ID()
	if turnID == "" {
		t.Fatalf("expected a turn ID before cancellation\nstderr:\n%s", stderr.String())
	}

	waitCtx, stopWaiting := context.WithTimeout(ctx, 10*time.Second)
	defer stopWaiting()
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	done := make(chan error, 1)
	go func() {
		_, err := handle.Run(runCtx)
		done <- err
	}()
	select {
	case <-providerStarted:
	case err := <-done:
		t.Fatalf("turn ended before the provider stream opened: %v\nstderr:\n%s", err, stderr.String())
	case <-waitCtx.Done():
		t.Fatalf("wait for the local provider to open the stream: %v\nstderr:\n%s", waitCtx.Err(), stderr.String())
	}
	cancelRun()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatalf("Run returned %v, want exact context.Canceled\nstderr:\n%s", err, stderr.String())
		}
	case <-waitCtx.Done():
		t.Fatalf("wait for Run to return after cancellation: %v\nstderr:\n%s", waitCtx.Err(), stderr.String())
	}

	for {
		note, err := notifications.Next(waitCtx)
		if err != nil {
			t.Fatalf("wait for turn %q to be interrupted: %v\nstderr:\n%s", turnID, err, stderr.String())
		}
		if note.Method != "turn/completed" {
			continue
		}
		completed, ok := note.Params.(protocol.TurnCompletedNotification)
		if !ok || completed.Turn == nil {
			t.Fatalf("invalid turn completion: %s", note.Raw)
		}
		if completed.ThreadID != thread.ID() || completed.Turn.ID != turnID {
			continue
		}
		if status := completed.Turn.Status; status != protocol.TurnStatusInterrupted {
			t.Fatalf("turn %q completed with status %q, want interrupted\nstderr:\n%s", turnID, status, stderr.String())
		}
		return
	}
}
