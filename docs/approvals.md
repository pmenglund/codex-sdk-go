# Approvals

Configure app-server requests with optional callbacks. Unset callbacks return
`rpc.ErrServerRequestUnsupported`, so adding a future server request does not
break existing applications at compile time.

## Reject requests or handle them individually

```go
logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
client, err := codex.New(ctx, codex.Options{
    Logger:         logger,
    RequestHandler: codex.RejectingApprovalCallbacks(),
})
```

For custom logic, set only the callbacks your application supports:

```go
callbacks := &codex.ServerRequestCallbacks{
    ApproveFileChange: func(ctx context.Context, request protocol.FileChangeRequestApprovalParams) (*protocol.FileChangeRequestApprovalResponse, error) {
        return &protocol.FileChangeRequestApprovalResponse{
            Decision: protocol.FileChangeApprovalDecisionDecline,
        }, nil
    },
}
client, err := codex.New(ctx, codex.Options{RequestHandler: callbacks})
```

## Command retries

Handle each `ApproveCommandExecution` callback independently. An initial
command approval normally has a nil `ApprovalID`. If Codex asks to retry
outside the sandbox, the new request has the same `ItemID` and a distinct
`ApprovalID`. Ask again and keep the original decision separate. Subcommands
and stdin requests also use approval IDs, so a non-nil ID alone does not
identify a retry.

`AutoApproveHandler` accepts ordinary command retries automatically. Use a
custom callback if a person must decide whether to allow the retry.

## Wait for a human decision

For a human approval that may stay pending, return a deferred response from
the callback. This lets the client deliver approvals from other threads while
the app waits for a decision.

```go
callbacks := &codex.ServerRequestCallbacks{
    ApproveCommandExecution: func(_ context.Context, request protocol.CommandExecutionRequestApprovalParams) (*protocol.CommandExecutionRequestApprovalResponse, error) {
        return rpc.DeferServerResponse(func(ctx context.Context) (*protocol.CommandExecutionRequestApprovalResponse, error) {
            decision, err := askUser(ctx, request)
            if err != nil {
                return nil, err
            }
            return &protocol.CommandExecutionRequestApprovalResponse{Decision: decision}, nil
        })
    },
}
```

Implement `askUser` to present the request and wait for a decision using the
resolver context. Codex resolving the request or closing the connection
cancels that context. The client allows 64 pending deferred replies by default.
When it reaches that limit, it sends `rpc.ServerRequestBusyCode` without
running the resolver. Low-level clients can set
`rpc.ClientOptions.MaxDeferredServerRequests` to change the limit.

## Handler compatibility and concurrency

`Options.ApprovalHandler` and the broad generated `rpc.ServerRequestHandler`
remain as deprecated compatibility surfaces. Low-level handlers that must
implement only selected methods can embed `rpc.UnimplementedServerRequestHandler`.
For methods whose historical Go spelling used non-canonical initialisms, such
as `McpServerElicitationRequest`, implement the exported canonical capability
interface (for example, `rpc.MCPServerElicitationRequestHandler`); dispatch
prefers that method over the legacy spelling. The client may invoke different
server-request callbacks concurrently, so callbacks that share state must be
concurrency-safe.

## Automatic approvals

Use `AutoApproveHandler` only in a trusted environment. It accepts command,
file-change, and permission requests, but declines `humanCommand` requests
that require a fresh human decision. Its default logs are redacted. If
sensitive command and path logging is explicitly required, construct
`NewUnsafeLoggingAutoApproveHandler(logger)` and protect those logs accordingly.
Use `codex.AutoApproveCallbacks(codex.AutoApproveHandler{Logger: logger})` to
attach the handler with redacted logging to the callback API. The unsafe
handler can be passed to the same adapter when explicitly required.

See the [approvals example](../examples/approvals) for a runnable client that declines requests.
