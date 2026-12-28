# Low-level RPC

Use the generated RPC client for operations outside the [high-level SDK](usage.md).
The [low-level RPC example](../examples/low_level_rpc) lists models.

```go
rpcClient := client.Client()
models, err := rpcClient.ModelList(ctx, protocol.ModelListParams{})
```

## Transports and limits

Use checked constructors such as `rpc.NewClientChecked`,
`rpc.NewConnTransportChecked`, and `rpc.NewReplayTransportChecked` when a
dependency is dynamic. Their legacy counterparts panic immediately on invalid
programmer input instead of failing later in a background goroutine.

All outbound writes are serialized through a bounded queue. `Call` and
`Notify` return when their contexts end; with a legacy `rpc.Transport`, the
underlying write may remain blocked until `Close`. Implement
`rpc.ContextTransport` when writes themselves must observe cancellation.
App-server request handling defaults to four workers and a queue of 64; tune
`rpc.ClientOptions.ServerRequestWorkers` and
`ServerRequestQueueCapacity` when using the low-level client.

Inbound JSON-RPC messages are limited to 8 MiB by default. Set
`rpc.ClientOptions.MaxMessageBytes` to apply a smaller client-side acceptance
limit. Built-in line transports retain the 8 MiB allocation ceiling even if
the client option is larger. Custom transports return an already allocated
string, so they must enforce their own read/allocation limit; the client option
then rejects oversized returned values. Oversized messages close the client
with an error matching `rpc.ErrMessageTooLarge`.

## Notification queues

Low-level `rpc.Client.SubscribeNotifications` buffers at most the requested number
of pending notifications (64 by default). If a consumer falls behind, only that
iterator closes and `Next` returns an `rpc.NotificationOverflowError`; JSON-RPC
responses and other subscribers continue normally.

Turn handles queue events for their own thread and global notifications.
Low-level callers can use `rpc.Client.SubscribeThreadNotifications` for the
same thread filter. A burst of events admitted to the queue can still overflow
it.

```go
note, err := iterator.Next(ctx)
var overflow *rpc.NotificationOverflowError
if errors.As(err, &overflow) {
    // Events were lost. Increase the capacity, drain faster, and subscribe
    // again; overflow.Capacity reports the exhausted hard limit.
}
```

## Resuming a thread

Subscribe before calling `ThreadResume` if you need to follow a running turn.
After the response, Codex can replay `item/started` for unfinished items
missing from that response. Merge these by item ID. A replay can already
contain assistant text or the last 20,000 characters of command output.
Commands that outlive their turn can still finish without a start event.

If you cache item pages across a resume, read `ThreadTurnsListResponse.ItemsRevision`
with `ItemsView: protocol.TurnItemsViewNotLoaded` before fetching the items.
Read it again after both the fetch and resume finish. Reuse the pages only
if both revisions and `ThreadResumeResponse.ItemsRevision` are non-nil and
all three strings match. Otherwise, fetch the items again.

For eligible experimental summaries, finish all metadata pages before the last
revision check. Reuse summaries only for turns that remain completed, with the
same ordered turn IDs and output options. Always use fresh headers and cursors.

## Protocol unions

Discriminated protocol unions are concrete generated wrapper types rather than
`interface{}`. Construct values with functions such as
`protocol.NewUserInput`, inspect the typed `Kind`, and use `RawJSON` when a
variant-specific payload is needed:

```go
input, err := protocol.NewUserInput(map[string]any{
    "type": "text",
    "text": "Inspect the repository",
})
if err != nil {
    return err
}
if input.Kind() == protocol.UserInputKindText {
    var payload struct {
        Text string `json:"text"`
    }
    if err := json.Unmarshal(input.RawJSON(), &payload); err != nil {
        return err
    }
}
```

Constructors validate JSON encoding, the required non-empty discriminator, and
required-field presence for known variants. Field value types and other schema
constraints remain server-validated. Known variants have generated kind
constants; a well-formed future discriminator remains round-trippable and
reports `IsKnown() == false`. Existing opaque schemas remain `interface{}` only
through reviewed generator allowlists, and generation fails when a new weak
fallback appears. The generated wrappers, including `UserInput`,
`ResponseItem`, `SandboxPolicy`, `ThreadStatus`, and `LoginAccountParams`, are
listed in [unions_gen.go](../protocol/unions_gen.go).

See [Upgrading](../UPGRADING.md#migrating-older-sdk-clients) for older type and method names.
