# Using the SDK

Start with the [quickstart](../README.md#quickstart). The snippets below
use its `ctx`, `client`, and `thread` variables.

`New` uses its context for initialization. Once it returns successfully,
canceling that context leaves the app-server running. Call `client.Close()`
when you finish using the client.

## Account, models, and threads

High-level helpers wrap common app-server operations without requiring direct JSON-RPC calls.

```go
account, err := client.Account(ctx, codex.AccountOptions{})
models, err := client.ListModels(ctx, codex.ListModelsOptions{})
threads, err := client.ListThreads(ctx, codex.ThreadListOptions{})
```

Thread list, read, fork, and unarchive helpers return concrete protocol values.
To sort a thread list, use `protocol.SortDirection` and `protocol.ThreadSortKey`.

Thread values also expose lifecycle helpers:

```go
if _, err := thread.SetName(ctx, "Investigation"); err != nil {
    panic(err)
}

forked, _, err := thread.Fork(ctx, codex.ThreadForkOptions{})
if err != nil {
    panic(err)
}

_ = forked
```

For operations outside the high-level API, use the [RPC client](rpc.md).

## Streaming

Use `RunStreamed` to receive notifications as the turn progresses.

```go
prompt := "Inspect the repo"
stream, err := thread.RunStreamed(ctx, []codex.Input{codex.TextInput(prompt)}, nil)
if err != nil {
    panic(err)
}

defer stream.Close()

for {
    note, err := stream.Next(ctx)
    if err != nil {
        panic(err)
    }
    fmt.Printf("%s\n", note.Method)
    if done, err := codex.TurnOutcome(note); done {
        if err != nil {
            panic(err)
        }
        break
    }
}
```

`RunStreamed` returns thread-scoped events plus notifications that omit `threadId` (for example account/session updates) so global events are not silently dropped.

## Turn handles

Use `StartTurn` when you need to steer or interrupt a running turn.

```go
handle, err := thread.StartTurn(ctx, []codex.Input{codex.TextInput("Inspect the repo")}, nil)
if err != nil {
    panic(err)
}
defer handle.Close()

if _, err := handle.Steer(ctx, []codex.Input{codex.TextInput("Focus on tests")}); err != nil {
    panic(err)
}

result, err := handle.Run(ctx)
if err != nil {
    panic(err)
}

fmt.Println(result.FinalResponse)
```

For long turns where you only need the answer and metadata, call
`thread.RunSummary(ctx, prompt, opts)` or `handle.RunSummary(ctx)`. Both return
a `*codex.TurnResult` with the turn ID, status, timestamps, token usage, final
response and any error message. Its `Notifications` and `Items` slices are nil.
Use `StartTurn` followed by `RunSummary` for structured inputs.

`TurnHandle` owns its notification subscription. Both blocking methods close it
on return. Call `Close` if you stop consuming a turn yourself.

Choose one way to consume a handle. Call `Run` or `RunSummary`, call `Next`
repeatedly, or use the stream returned by `Stream`. Mixing styles or consuming concurrently
returns `codex.ErrTurnConsumptionMode` immediately.

The handle stays bound to the turn ID returned by `turn/start`. It skips
notifications labeled with a different thread or turn ID and still exposes
global events. If the start reply has no turn ID, the handle learns it from
a `turn/started` event for its thread. Until then, it skips events carrying a
turn ID.

### Results and errors

If a turn fails, both blocking methods return the partial result and a
`*codex.TurnError`. Its `Result` points to the returned result and its `Raw`
field retains the terminal error payload even in summary mode.
Use `errors.Is(err, codex.ErrTurnFailed)` to classify the failure and
`errors.As` to inspect its structured details, retry metadata, and raw payload.
Replace the `handle.Run` call and error check above with this block.

```go
result, err := handle.Run(ctx)
if errors.Is(err, codex.ErrTurnFailed) {
    var turnErr *codex.TurnError
    if errors.As(err, &turnErr) {
        fmt.Printf("received %d items before failure: %v\n", len(result.Items), turnErr.Detail)
    }
}
if err != nil {
    return err
}
```

A completion with an undecodable, omitted, or null turn, or a status other than
`completed`, `interrupted`, or `failed`, returns a `*codex.TurnError` with the raw notification and the partial
result.

`FinalResponse` uses completed `agentMessage` items with phase `final_answer`
and legacy messages with a missing or null phase. `Items` retains the raw
commentary and `partial_answer` items. A turn with only those phases leaves
`FinalResponse` empty.

### Cancellation

Canceling or expiring the context passed to `Run`, `RunInputs`, or
`RunSummary` best-effort interrupts the remote turn before returning the
original context error. Cleanup is bounded to two seconds. To detach without
interrupting remote work, use `RunStreamed` (or `StartTurn` plus manual `Next`)
and close only the local stream or handle.

For notification buffering and overflow, see [notification queues](rpc.md#notification-queues).

## Structured output

Provide a JSON Schema to constrain the final assistant message.

```go
prompt := "Summarize repo status"
schema := codex.MustJSON(map[string]any{
    "type": "object",
    "properties": map[string]any{
        "summary": map[string]any{"type": "string"},
        "status": map[string]any{"type": "string", "enum": []string{"ok", "action_required"}},
    },
    "required": []string{"summary", "status"},
    "additionalProperties": false,
})

result, err := thread.RunInputs(ctx, []codex.Input{codex.TextInput(prompt)}, &codex.TurnOptions{
    OutputSchema: schema,
})
if err != nil {
    return err
}
fmt.Println(result.FinalResponse)
```

## JSON-typed options

Fields like `ApprovalPolicy`, `SandboxPolicy`, `Effort`, `Summary`, and `OutputSchema` accept any JSON-marshalable value. If you already have raw JSON, pass a `json.RawMessage` (or `codex.MustJSON(...)`) to avoid double encoding.

For common values, prefer typed constants from this package:

- `codex.ApprovalPolicyNever`, `codex.ApprovalPolicyOnFailure`, `codex.ApprovalPolicyOnRequest`, `codex.ApprovalPolicyUntrusted`
- `codex.SandboxModeReadOnly`, `codex.SandboxModeWorkspaceWrite`, `codex.SandboxModeDangerFullAccess`
- `codex.ReasoningEffortNone`, `codex.ReasoningEffortMinimal`, `codex.ReasoningEffortLow`, `codex.ReasoningEffortMedium`, `codex.ReasoningEffortHigh`, `codex.ReasoningEffortXHigh`

See [Approvals](approvals.md) to handle approval requests in your application.

## Inputs and overload errors

Use helpers to build structured inputs:

```go
inputs := []codex.Input{
    codex.TextInput("Inspect this file"),
    codex.MentionInput("AGENTS.md"),
}
```

Overload classification uses ordinary Go errors:

```go
if codex.IsOverloaded(err) && operationIsIdempotent {
    // Retry according to your caller policy.
}
```

`IsOverloaded` classifies structured overload failures; it does not prove that
repeating an operation is safe. Base retries on idempotency or an
application-level idempotency key. `IsRetryable` remains as a deprecated alias
for source compatibility.

## Codex CLI compatibility

When the SDK spawns `codex`, it requires the CLI major/minor version to match
the generated protocol version; patch differences are accepted. A mismatch,
missing binary, or unparseable version returns `*codex.CodexCompatibilityError`
before the process starts. Set `CompatibilityPolicy: codex.Warn` only after
validating compatibility (and provide a logger to see the warning), or
`codex.Ignore` to skip the probe. Custom transports are never probed.
