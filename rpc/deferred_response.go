package rpc

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
)

// DeferServerResponse lets a server request callback supply its reply later.
// Return its result and error directly from the callback. If the client admits
// the deferral, it frees the request worker and runs resolve once in a
// separate goroutine. Use the callback's usual response type for T.
//
// Resolve may wait for a human decision and must return when its context is
// canceled. The client cancels it when the connection closes or the app-server
// resolves the request. Returning a result or an error completes the original
// request. A full deferred-request limit rejects the deferral without calling
// resolve.
func DeferServerResponse[T any](resolve func(context.Context) (T, error)) (T, error) {
	var result T
	if resolve == nil {
		return result, errors.New("deferred server response resolver is nil")
	}
	return result, &deferredServerResponse{
		resolve: func(ctx context.Context) (any, error) { return resolve(ctx) },
	}
}

type deferredServerResponse struct {
	resolve func(context.Context) (any, error)
}

// Error describes the callback's request to defer its reply.
func (*deferredServerResponse) Error() string { return "server response deferred" }

type incomingServerRequest struct {
	JSONRPCRequest
	key    string
	ctx    context.Context
	cancel context.CancelFunc
}

func (c *Client) trackServerRequest(req JSONRPCRequest) *incomingServerRequest {
	key := req.ID.Key()
	c.incomingMu.Lock()
	if c.ensureOpen() != nil {
		c.incomingMu.Unlock()
		return nil
	}
	if c.incoming[key] != nil {
		c.incomingMu.Unlock()
		c.logger.Warn("discarded duplicate server request", slog.String("method", req.Method))
		return nil
	}
	ctx, cancel := context.WithCancel(c.requestContext())
	request := &incomingServerRequest{JSONRPCRequest: req, key: key, ctx: ctx, cancel: cancel}
	c.incoming[key] = request
	c.incomingMu.Unlock()
	return request
}

func (c *Client) releaseServerRequest(req *incomingServerRequest) {
	c.incomingMu.Lock()
	if c.incoming[req.key] == req {
		delete(c.incoming, req.key)
	}
	c.incomingMu.Unlock()
	req.cancel()
}

// claimServerReply orders committing a reply against server-side resolution.
// Once claimed, the writer may transmit the reply and the ID may be reused.
func (c *Client) claimServerReply(req *incomingServerRequest) bool {
	c.incomingMu.Lock()
	defer c.incomingMu.Unlock()
	if c.incoming[req.key] != req || req.ctx.Err() != nil {
		return false
	}
	delete(c.incoming, req.key)
	return true
}

func (c *Client) resolveServerRequest(params json.RawMessage) {
	var notification struct {
		ID RequestID `json:"requestId"`
	}
	if err := json.Unmarshal(params, &notification); err != nil || notification.ID.IsZero() {
		return
	}
	c.incomingMu.Lock()
	if request := c.incoming[notification.ID.Key()]; request != nil {
		request.cancel()
	}
	c.incomingMu.Unlock()
}

func (c *Client) startDeferredServerResponse(req *incomingServerRequest, resolution *deferredServerResponse) bool {
	if req.ctx.Err() != nil {
		return false
	}
	select {
	case c.deferredSlots <- struct{}{}:
		go c.runDeferredServerResponse(req, resolution)
		return true
	default:
		c.replyServerRequestError(req, ServerRequestBusyCode, "deferred server request limit reached")
		return false
	}
}

func (c *Client) runDeferredServerResponse(req *incomingServerRequest, resolution *deferredServerResponse) {
	defer func() {
		c.releaseServerRequest(req)
		<-c.deferredSlots
	}()
	defer c.recoverServerRequestPanic(req)

	if req.ctx.Err() != nil {
		return
	}
	result, err := resolution.resolve(req.ctx)
	c.replyServerRequest(req, result, err)
}
