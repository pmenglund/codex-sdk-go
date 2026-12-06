package rpc

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"testing"
	"time"
)

func TestIteratorDrainsBeforeEOF(t *testing.T) {
	local, peer := net.Pipe()
	defer peer.Close()
	c := NewClient(NewConnTransport(local), ClientOptions{})
	defer c.Close()
	iter := c.SubscribeNotifications(2)
	defer iter.Close()
	for _, method := range []string{"turn/started", "turn/completed"} {
		if _, err := fmt.Fprintf(peer, "{\"method\":%q,\"params\":{}}\n", method); err != nil {
			t.Fatal(err)
		}
	}
	peer.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second*5)
	defer cancel()
	select {
	case <-c.done:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	for _, want := range []string{"turn/started", "turn/completed"} {
		n, err := iter.Next(ctx)
		if err != nil || n.Method != want {
			t.Fatalf("want %s, got %s, %v", want, n.Method, err)
		}
	}
	if _, err := iter.Next(ctx); !errors.Is(err, io.EOF) {
		t.Fatalf("want EOF, got %v", err)
	}
}

// The peer can reply and close before the writer goroutine reports success.
type delayedWriteAck struct {
	Transport
	release chan struct{}
}

func (d delayedWriteAck) WriteLine(line string) error {
	err := d.Transport.WriteLine(line)
	<-d.release
	return err
}

func TestMatchedReplyBeforeEOF(t *testing.T) {
	local, peer := net.Pipe()
	defer peer.Close()
	release := make(chan struct{})
	c := NewClient(delayedWriteAck{NewConnTransport(local), release}, ClientOptions{})
	defer c.Close()
	defer close(release)
	go func() {
		defer peer.Close()
		if _, err := bufio.NewReader(peer).ReadString('\n'); err == nil {
			fmt.Fprintln(peer, `{"id":1,"result":42}`)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var result int
	if err := c.Call(ctx, "ping", nil, &result); err != nil || result != 42 {
		t.Fatalf("want matched reply 42, got %d, %v", result, err)
	}
}
