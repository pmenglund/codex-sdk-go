package rpc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"

	"github.com/pmenglund/codex-sdk-go/protocol"
)

type commandApprovalHandler struct {
	UnimplementedServerRequestHandler
	approve func(context.Context, protocol.CommandExecutionRequestApprovalParams) (*protocol.CommandExecutionRequestApprovalResponse, error)
}

func (h commandApprovalHandler) ItemCommandExecutionRequestApproval(ctx context.Context, params protocol.CommandExecutionRequestApprovalParams) (*protocol.CommandExecutionRequestApprovalResponse, error) {
	return h.approve(ctx, params)
}

func pushCommandApproval(transport *channelTransport, id RequestID, thread string) {
	transport.pushReadLine(mustJSON(JSONRPCRequest{
		ID: id, Method: "item/commandExecution/requestApproval",
		Params: mustRaw(protocol.CommandExecutionRequestApprovalParams{ThreadID: thread, TurnID: "turn", ItemID: "item"}),
	}))
}

func pushServerRequestResolved(transport *channelTransport, id RequestID, thread string) {
	transport.pushReadLine(mustJSON(JSONRPCNotification{
		Method: "serverRequest/resolved",
		Params: mustRaw(map[string]any{"requestId": id, "threadId": thread}),
	}))
}

func commandApprovalResponse(decision string) *protocol.CommandExecutionRequestApprovalResponse {
	return &protocol.CommandExecutionRequestApprovalResponse{Decision: protocol.MustCommandExecutionApprovalDecision(decision)}
}

func requireServerReply(t *testing.T, transport *channelTransport, count int, reply any) {
	t.Helper()
	writes := transport.waitForWrites(t, count)
	want := mustJSON(reply)
	if len(writes) != count || writes[count-1] != want {
		t.Fatalf("writes = %v, want %d replies ending with %s", writes, count, want)
	}
}

func TestDeferredServerResponseReleasesDispatchWorkers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		transport := newChannelTransport()
		ids := []RequestID{
			NewIntRequestID(9007199254740993), NewStringRequestID("9007199254740993"),
			NewIntRequestID(3), NewIntRequestID(4), NewIntRequestID(5),
		}
		threads := make([]string, len(ids))
		decisions := make(map[string]chan string, len(ids))
		for i := range ids {
			threads[i] = fmt.Sprintf("thread-%d", i+1)
			decisions[threads[i]] = make(chan string)
		}
		proposals := make(chan string, len(ids))
		handler := commandApprovalHandler{approve: func(_ context.Context, params protocol.CommandExecutionRequestApprovalParams) (*protocol.CommandExecutionRequestApprovalResponse, error) {
			return DeferServerResponse(func(ctx context.Context) (*protocol.CommandExecutionRequestApprovalResponse, error) {
				proposals <- params.ThreadID
				select {
				case decision := <-decisions[params.ThreadID]:
					return commandApprovalResponse(decision), nil
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			})
		}}
		client := NewClient(transport, ClientOptions{RequestHandler: handler})
		defer client.Close()

		for i, id := range ids {
			pushCommandApproval(transport, id, threads[i])
		}
		synctest.Wait()
		if len(proposals) != len(ids) {
			t.Fatalf("received %d of %d proposals while decisions were pending", len(proposals), len(ids))
		}
		seen := make(map[string]bool, len(ids))
		for range ids {
			seen[<-proposals] = true
		}
		if writes := transport.waitForWrites(t, 0); len(writes) != 0 {
			t.Fatalf("replied before any decisions: %v", writes)
		}
		for i := len(ids) - 1; i >= 0; i-- {
			thread := threads[i]
			if !seen[thread] {
				t.Fatalf("missing proposal for %s", thread)
			}
			decision := "decline"
			if i%2 == 0 {
				decision = "cancel"
			}
			decisions[thread] <- decision
			requireServerReply(t, transport, len(ids)-i, JSONRPCResponse{ID: ids[i], Result: mustRaw(commandApprovalResponse(decision))})
		}
	})
}

func TestDeferredServerResponseLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		transport := newChannelTransport()
		started := make(chan string, 4)
		release := make(chan struct{})
		handler := commandApprovalHandler{approve: func(_ context.Context, params protocol.CommandExecutionRequestApprovalParams) (*protocol.CommandExecutionRequestApprovalResponse, error) {
			if params.ThreadID == "immediate" {
				return commandApprovalResponse("decline"), nil
			}
			return DeferServerResponse(func(ctx context.Context) (*protocol.CommandExecutionRequestApprovalResponse, error) {
				started <- params.ThreadID
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-release:
					return commandApprovalResponse("cancel"), nil
				}
			})
		}}
		client := NewClient(transport, ClientOptions{RequestHandler: handler, MaxDeferredServerRequests: 1})
		defer client.Close()

		pushCommandApproval(transport, NewIntRequestID(1), "first")
		synctest.Wait()
		pushCommandApproval(transport, NewIntRequestID(2), "excess")
		requireServerReply(t, transport, 1, JSONRPCError{
			ID: NewIntRequestID(2), Error: JSONRPCErrorDetail{Code: ServerRequestBusyCode, Message: "deferred server request limit reached"},
		})
		if len(started) != 1 || <-started != "first" {
			t.Fatal("only the first resolver should have started")
		}
		pushCommandApproval(transport, NewIntRequestID(3), "immediate")
		requireServerReply(t, transport, 2, JSONRPCResponse{ID: NewIntRequestID(3), Result: mustRaw(commandApprovalResponse("decline"))})

		close(release)
		requireServerReply(t, transport, 3, JSONRPCResponse{ID: NewIntRequestID(1), Result: mustRaw(commandApprovalResponse("cancel"))})
		pushCommandApproval(transport, NewIntRequestID(4), "next")
		requireServerReply(t, transport, 4, JSONRPCResponse{ID: NewIntRequestID(4), Result: mustRaw(commandApprovalResponse("cancel"))})
	})
}

func TestDeferredServerResponseCanceledOnConnectionClose(t *testing.T) {
	for _, closeClient := range []bool{true, false} {
		name := "disconnect"
		if closeClient {
			name = "client close"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				transport := newChannelTransport()
				started, canceled := make(chan struct{}), make(chan struct{})
				handler := commandApprovalHandler{approve: func(context.Context, protocol.CommandExecutionRequestApprovalParams) (*protocol.CommandExecutionRequestApprovalResponse, error) {
					return DeferServerResponse(func(ctx context.Context) (*protocol.CommandExecutionRequestApprovalResponse, error) {
						close(started)
						<-ctx.Done()
						close(canceled)
						return commandApprovalResponse("decline"), nil
					})
				}}
				client := NewClient(transport, ClientOptions{RequestHandler: handler})
				defer client.Close()
				pushCommandApproval(transport, NewIntRequestID(1), "thread")
				synctest.Wait()
				select {
				case <-started:
				default:
					t.Fatal("resolver never started")
				}
				if closeClient {
					if err := client.Close(); err != nil {
						t.Fatal(err)
					}
				} else if err := transport.Close(); err != nil {
					t.Fatal(err)
				}
				if writes := transport.waitForWrites(t, 0); len(writes) != 0 {
					t.Fatalf("wrote a late reply after closing: %v", writes)
				}
				select {
				case <-canceled:
				default:
					t.Fatal("resolver context was not canceled")
				}
				if len(client.deferredSlots) != 0 || len(client.incoming) != 0 {
					t.Fatal("closed client retained a deferred slot or request")
				}
			})
		})
	}
}

func TestDeferredServerResponseResolvedByExactID(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		transport := newChannelTransport()
		canceled := make(chan string, 3)
		started := make(chan string, 3)
		handler := commandApprovalHandler{approve: func(_ context.Context, params protocol.CommandExecutionRequestApprovalParams) (*protocol.CommandExecutionRequestApprovalResponse, error) {
			return DeferServerResponse(func(ctx context.Context) (*protocol.CommandExecutionRequestApprovalResponse, error) {
				started <- params.ThreadID
				<-ctx.Done()
				canceled <- params.ThreadID
				return commandApprovalResponse("decline"), nil
			})
		}}
		client := NewClient(transport, ClientOptions{RequestHandler: handler, MaxDeferredServerRequests: 2})
		defer client.Close()
		notifications := client.SubscribeNotifications(4)
		defer notifications.Close()
		first := NewIntRequestID(9007199254740993)
		other := NewIntRequestID(9007199254740992)
		pushCommandApproval(transport, first, "first")
		pushCommandApproval(transport, other, "other")
		pushCommandApproval(transport, first, "duplicate")
		synctest.Wait()
		if len(started) != 2 {
			t.Fatalf("started %d resolvers, want two unique requests", len(started))
		}

		transport.pushReadLine(mustJSON(JSONRPCNotification{
			Method: "serverRequest/resolved",
			Params: json.RawMessage(`{"requestId":null,"threadId":"first"}`),
		}))
		pushServerRequestResolved(transport, NewStringRequestID("9007199254740993"), "first")
		pushServerRequestResolved(transport, first, "first")
		if writes := transport.waitForWrites(t, 0); len(writes) != 0 {
			t.Fatalf("wrote a reply to a resolved request: %v", writes)
		}
		if len(canceled) != 1 || <-canceled != "first" {
			t.Fatal("only the exact numeric ID should have been canceled")
		}
		for range 3 {
			notification, err := notifications.Next(context.Background())
			if err != nil || notification.Method != "serverRequest/resolved" {
				t.Fatalf("resolution notification = %#v, %v", notification, err)
			}
		}
		pushCommandApproval(transport, NewIntRequestID(3), "next")
		synctest.Wait()
		if len(started) != 3 {
			t.Fatal("server resolution did not free a deferred slot")
		}
	})
}

func TestDeferredServerResponseResolvedBeforeDeferral(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		transport := newChannelTransport()
		release := make(chan struct{})
		dispatched := make(chan string, 3)
		started := make(chan struct{}, 2)
		handler := commandApprovalHandler{approve: func(ctx context.Context, params protocol.CommandExecutionRequestApprovalParams) (*protocol.CommandExecutionRequestApprovalResponse, error) {
			dispatched <- params.ThreadID
			if params.ThreadID == "live" {
				return commandApprovalResponse("decline"), nil
			}
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			return DeferServerResponse(func(context.Context) (*protocol.CommandExecutionRequestApprovalResponse, error) {
				started <- struct{}{}
				return commandApprovalResponse("cancel"), nil
			})
		}}
		client := NewClient(transport, ClientOptions{RequestHandler: handler, ServerRequestWorkers: 1})
		defer client.Close()
		pushCommandApproval(transport, NewIntRequestID(1), "dispatching")
		synctest.Wait()
		pushCommandApproval(transport, NewIntRequestID(2), "queued")
		pushServerRequestResolved(transport, NewIntRequestID(1), "dispatching")
		pushServerRequestResolved(transport, NewIntRequestID(2), "queued")
		pushCommandApproval(transport, NewIntRequestID(3), "live")
		synctest.Wait()
		close(release)
		requireServerReply(t, transport, 1, JSONRPCResponse{ID: NewIntRequestID(3), Result: mustRaw(commandApprovalResponse("decline"))})
		if len(dispatched) != 2 || <-dispatched != "dispatching" || <-dispatched != "live" || len(started) != 0 {
			t.Fatal("a resolved request reached a resolver or the queued callback")
		}
	})
}

func TestDeferredServerResponseFailures(t *testing.T) {
	tests := []struct {
		name    string
		resolve func(context.Context) (*protocol.CommandExecutionRequestApprovalResponse, error)
		detail  JSONRPCErrorDetail
	}{
		{
			name: "resolver error",
			resolve: func(context.Context) (*protocol.CommandExecutionRequestApprovalResponse, error) {
				return nil, errors.New("private callback error")
			},
			detail: JSONRPCErrorDetail{Code: ServerRequestHandlerErrorCode, Message: "server request handler failed"},
		},
		{
			name: "resolver panic",
			resolve: func(context.Context) (*protocol.CommandExecutionRequestApprovalResponse, error) {
				panic("private callback panic")
			},
			detail: JSONRPCErrorDetail{Code: ServerRequestInternalErrorCode, Message: "server request handler panicked"},
		},
		{
			name:   "nil resolver",
			detail: JSONRPCErrorDetail{Code: ServerRequestHandlerErrorCode, Message: "server request handler failed"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				transport := newChannelTransport()
				handler := commandApprovalHandler{approve: func(_ context.Context, params protocol.CommandExecutionRequestApprovalParams) (*protocol.CommandExecutionRequestApprovalResponse, error) {
					if params.ThreadID == "next" {
						return DeferServerResponse(func(context.Context) (*protocol.CommandExecutionRequestApprovalResponse, error) {
							return commandApprovalResponse("decline"), nil
						})
					}
					return DeferServerResponse(test.resolve)
				}}
				client := NewClient(transport, ClientOptions{RequestHandler: handler, MaxDeferredServerRequests: 1})
				defer client.Close()
				pushCommandApproval(transport, NewIntRequestID(1), "first")
				requireServerReply(t, transport, 1, JSONRPCError{ID: NewIntRequestID(1), Error: test.detail})
				pushCommandApproval(transport, NewIntRequestID(2), "next")
				requireServerReply(t, transport, 2, JSONRPCResponse{ID: NewIntRequestID(2), Result: mustRaw(commandApprovalResponse("decline"))})
			})
		})
	}
}

func TestSandboxRetryGetsIndependentApproval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		transport := newChannelTransport()
		handler := commandApprovalHandler{approve: func(_ context.Context, params protocol.CommandExecutionRequestApprovalParams) (*protocol.CommandExecutionRequestApprovalResponse, error) {
			if params.ItemID != "item" || params.Kind != protocol.CommandExecutionApprovalKindCommand {
				t.Errorf("unexpected approval for item %q, kind %q", params.ItemID, params.Kind)
			}
			if params.ApprovalID == nil {
				return commandApprovalResponse("accept"), nil
			}
			if *params.ApprovalID != "retry" {
				t.Errorf("unexpected retry approval ID %q", *params.ApprovalID)
			}
			return commandApprovalResponse("decline"), nil
		}}
		client := NewClient(transport, ClientOptions{RequestHandler: handler})
		defer client.Close()

		for i, request := range []struct {
			approvalID any
			decision   string
		}{{nil, "accept"}, {"retry", "decline"}} {
			id := NewIntRequestID(int64(i + 1))
			transport.pushReadLine(mustJSON(JSONRPCRequest{
				ID: id, Method: "item/commandExecution/requestApproval",
				Params: mustRaw(map[string]any{
					"threadId": "thread", "turnId": "turn", "itemId": "item",
					"startedAtMs": 1, "environmentId": nil, "approvalId": request.approvalID,
				}),
			}))
			requireServerReply(t, transport, i+1, JSONRPCResponse{ID: id, Result: mustRaw(commandApprovalResponse(request.decision))})
		}
	})
}
