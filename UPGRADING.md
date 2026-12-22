# Upgrading the Codex Go SDK

The [README](README.md#updating-to-protocol-01790) covers the latest update.
If you skipped releases, read the sections after your installed version
from oldest to newest. Each section describes the SDK at that release.
Use the [API migration guide](MIGRATIONS.md) to preview automatic edits
and find the remaining manual steps.

`protocol.GeneratedCodexVersion` identifies the upstream wire schema.
The Go module tag identifies the SDK release. Check
[CLI compatibility](docs/usage.md#codex-cli-compatibility) before upgrading.

## Updating to protocol 0.177.4

No Go code changes are needed when upgrading from v0.177.3. The stable
JSON schemas and RPC signatures are unchanged.

The SDK supports Codex CLI 0.177.x. In CLI 0.177.4, composer predictions
no longer inherit the access program selected for the source turn.

For earlier releases and migration examples, see [Upgrading](UPGRADING.md).
For `go fix` commands and manual replacements, see [Migrate deprecated APIs](MIGRATIONS.md).

## Updating to protocol 0.177.3

Use Codex CLI 0.177.x. Update Go to at least 1.26.12 on the 1.26 series
or 1.27.5 on the 1.27 series for standard library security fixes.

Existing RPC methods and handler interfaces keep their signatures.
If you construct `protocol.Turn`, `protocol.ConfigRequirements`
or `protocol.MCPServerStatus` with positional literals, switch to named fields
before upgrading. These structs gained fields.

- `Turn.ClientTurnID` is the optional caller-supplied ID. Keep using `Turn.ID`
  for server operations. Turn lists still return `[]protocol.Turn`.
- A nil `ConfigRequirements.AllowedModelProviders` means no list was supplied.
  A non-nil pointer to an empty list means no provider is permitted.
- `MCPServerStatus.HTTPURL` can include sensitive paths and query parameters.
  Use `HTTPOrigin` when you only need the scheme, host and port.
- Account plan switches should handle `hc_consumption`, `law` and `finserv`.

## Updating to protocol 0.175.0

`AccountRateLimitsReadWithParams` accepts a `ThreadID` to read limits from the
thread's provider. Calling `AccountRateLimitsRead` still uses the default
provider. Spend amounts are decimal strings, and a limit can be `"unlimited"`.
A nil `SpendControlLimitSnapshot.Unit` means credits. A nil
`ConfigRequirements.AllowLocal` means local sessions are allowed.

Notification handlers with an exhaustive switch should handle
`thread/sample/textDelta`. Its `ThreadSampleTextDeltaNotification` carries
provisional text and the original string or integer request ID as
`json.RawMessage`.

## Updating to protocol 0.174.0

This SDK targets Codex CLI 0.174.x. Upgrading from v0.167.2 adds six methods
to the deprecated `rpc.ClientRequests` interface. If you use the full
interface, regenerate your mocks and add these methods to custom implementations.

```go
AccountGatewayOAuthLoginWithParams(ctx context.Context, params *protocol.GatewayOAuthLoginParams) (*protocol.GatewayOAuthLoginResponse, error)
AccountGatewayOAuthReadWithParams(ctx context.Context, params *protocol.GatewayOAuthReadParams) (*protocol.GatewayOAuthReadResponse, error)
AccountSecuritySetupRead(ctx context.Context) (*protocol.GetAccountSecuritySetupResponse, error)
ModelProviderConfigWrite(ctx context.Context, params protocol.ModelProviderConfigWriteParams) (*protocol.ModelProviderConfigWriteResponse, error)
ModelProviderDefaultSet(ctx context.Context, params protocol.ModelProviderDefaultSetParams) (*protocol.ConfigWriteResponse, error)
ModelProviderList(ctx context.Context, params protocol.ModelProviderListParams) (*protocol.ModelProviderListResponse, error)
```

If a function only calls `ThreadList`, change its client parameter from
`rpc.ClientRequests` to an interface defined in your own package. Pass your
existing `*rpc.Client` as before, and give test doubles just the `ThreadList`
method.

```go
package app

import (
    "context"

    "github.com/pmenglund/codex-sdk-go/protocol"
    "github.com/pmenglund/codex-sdk-go/rpc"
)

type threadLister interface {
    ThreadList(ctx context.Context, params protocol.ThreadListParams) (*protocol.ThreadListResponse, error)
}

var _ threadLister = (*rpc.Client)(nil)

func loadThreadPage(ctx context.Context, client threadLister) (*protocol.ThreadListResponse, error) {
    return client.ThreadList(ctx, protocol.ThreadListParams{})
}
```

`AccountGatewayOAuthRead` and `AccountGatewayOAuthLogin` still send requests
without parameters. Use the `WithParams` methods to choose a provider or
request device authorization. The login result is still a map. Its
`DevicePrompt` method reads the optional device authorization prompt.

Existing dynamic tool callbacks can still return `ContentItems` and
`Success`. When the request advertises structured results, a callback can
return `StructuredContent` as raw JSON. A reply can also carry `ErrorMessage`
with `Success: false`. Send one result form per reply.

Numbers in `DynamicToolCallParams.Arguments` decode as `json.Number`,
including inside objects and arrays. Update callback code that expects
`float64` to read `json.Number` and convert it as needed.

Thread listing supports `IncludedThreadIDs` and `CurrentAccountOnly`. A
present empty inclusion list matches no threads. Partial thread-search
notifications preserve their JSON-RPC request ID, including large numeric IDs.

## Updating to protocol 0.167.2

This SDK targets Codex CLI 0.167.x. `protocol.UserInput` accepts audio with
either `url` or an uploaded `fileId`; `protocol.ContentItem` uses `audio_url`
or `file_id`. The raw-preserving wrappers retain both forms and unknown fields.
Existing `codex.AudioInput` and `codex.LocalAudioInput` constructors keep their
current wire format. Use the low-level protocol API for uploaded audio.

`thread/section/changed` is a typed notification. Its `sectionId` is a string
when a thread moves into a section and null when it leaves. Managed OTEL
requirements expose `LogSSEDeltas` as `log_sse_deltas`, including explicit false.

`CommandExecutionApprovalKindHumanCommand` requires a fresh human decision.
Both automatic approval handlers decline these requests. Low-level clients
opting into `InitializeCapabilities.RequiredHumanApproval` must also enable
`ExperimentalApi` and provide a custom callback that consults a person and
returns a one-time `accept`, `decline`, or `cancel`. The high-level client does
not advertise this capability. The experimental `thread/guardianReview` RPC
is outside this stable protocol export.

The minimum Go patch versions are now 1.26.11 and 1.27.4 to include the
standard-library security fix for [GO-2026-6859](https://pkg.go.dev/vuln/GO-2026-6859).

## Updating to protocol 0.166.0

The 0.166.0 update made thread-item raw wrappers preserve optional
`startedAtMs`/`completedAtMs` lifecycle timestamps and image `generationId`.
Process-exit notifications expose optional `OutputDrainTimedOut`, and thread
usage exposes optional `NativeUsageUsdMicros`, preserving an explicit zero.

Hook listing accepts `ThreadID` to inspect a loaded thread's environment hooks;
omit `Cwds` in that mode. Hook metadata retains `environmentId`. Hook run
notifications now have generated structs with a typed `HookRunSummary`, including
native `SourcePath` strings. Code assigning arbitrary values to the former
`HookStartedNotification` or `HookCompletedNotification` interfaces must use the
new structs. Existing handler signatures are unchanged.

Managed requirements include OTEL settings and network `ReviewDomains`. The
mixed string/object `OtelExporter` is `json.RawMessage`; other OTEL fields remain
typed. Exporter header values are redacted by the server. Account payloads
recognize GCP and retain ChatGPT `workspaceName`; `ModelProviderError` preserves
structured provider errors and unknown future variants. Additional context may
include an optional `Name`.

`review/start` now accepts inline delivery only. To review on another thread,
start that thread first and pass its ID. `ReviewDeliveryDetached` remains as a
deprecated source compatibility constant; Codex 0.166.x rejects its wire value.

## Updating to protocol 0.164.0

The 0.164.0 update added `rpc.Client.FeedbackSave`, which saves a feedback
ZIP to a previously unused absolute path on the app-server host and returns
that path. The caller owns the archive, including after a disconnected request.

Application requirements expose optional storage paths. MCP server status
exposes `ToolListMeta` as `json.RawMessage`, preserving opaque metadata and exact
numbers. Hook notification payloads can report `preModelRequest` and
`postModelRequest`, and plan types include `sci` and `sci_plus`.

Image-generation thread items accept inline `result` data, a durable `fileId`,
or both during the upstream migration. Their raw union wrappers preserve
`inputImages` provenance and unknown fields.

## Updating to protocol 0.163.0

The 0.163.0 update added `ThreadListOptions.ExcludedThreadIDs` and
`protocol.ThreadListParams.ExcludedThreadIDs` to exclude up to 100 thread IDs before
the server applies the page limit. Send the same exclusions on each page; nil
or empty means no exclusions. Invalid IDs or more than 100 entries are rejected
by the server.

Codex 0.163.0's default scan-and-repair listing can return an empty page for
same-second archived threads when `Limit` is 1 and the first thread is excluded.
The indexed path (`UseStateDBOnly: &enabled`, with `enabled := true`) returns the
remaining thread in this case; it skips rollout scanning and metadata repair.

`TurnToolOutput.Retain` requests retention of supplied output in model history.
The low-level notification parser recognizes `thread/readState/changed`, with
revision tokens and tagged unread positions. Response-item status, encrypted
content, and output-text annotations/logprobs remain available through the
raw-preserving union wrappers. Generated realtime voice constants include the
new upstream values.

## Updating to protocol 0.162.1

The 0.162.1 update added
`ThreadAttachmentOwnerList` for reverse attachment lookup and
`thread/prediction/updated` notifications with raw-preserving completed/failed
results. `TurnStartParams.ParentTurnID` and `RootTurnID` attribute delegated work;
leave them unset for work started directly by the user. Returned `Turn` values
expose nullable `RootTurnID`.

Goal set/clear parameters now accept optional `Origin` (`user` or `automatic`).
Missing origin does not supply user authorization. MCP OAuth responses and
completion notifications expose optional `LoginID` for matching login attempts.
Assistant message phases now include `partial_answer`, which may precede more
output or tools.

`CodexErrorInfo` is now an alias of `json.RawMessage`, preserving arbitrary
future error objects and large integers. Callers assigning strings or maps must
marshal those values first; use `json.Unmarshal` to inspect the received JSON.
`ResponseItem` recognizes `additional_tools` and preserves its arbitrary tool
payloads. Upstream removed `ModelProviderCapabilitiesReadResponse.NamespaceTools`;
that field is removed from the generated SDK type.

## Updating to protocol 0.160.0

The 0.160.0 update added gateway OAuth status,
login, and cancellation, plus thread attachment add/list/remove calls and their
notifications. Attachment payloads use `json.RawMessage` to preserve arbitrary JSON
numbers and future fields. Upstream removed `thread/rollback`; its generated method and
types are removed. Use `ThreadRevert` with an explicit `BeforeTurnID` instead.

History pagination still accepts `ThreadItemsListParams.Cursor` as a string
pointer. For an exclusive item position, construct a
`protocol.ThreadItemsListAnchor` with `protocol.NewThreadItemsListAnchor`, set
`CursorAnchor`, and provide a nonempty `TurnID`. Supplying both cursor forms is
an error. History entries expose optional `StartedAtMs` and `CompletedAtMs`.

Image inputs and function outputs accept either a URL or an uploaded file ID
through the existing raw-preserving union constructors. At least one image
source is required. Lifecycle responses retain `DisabledPluginIDs`, and resume
responses expose `CollaborationMode`. In low-level `TurnStartParams`, a nil
`DisabledPluginIDs` preserves the saved list; a pointer to an empty slice clears
it. These saved plugin IDs do not yet filter plugin capabilities upstream.

MCP tool calls expose descriptor UI metadata, and resource reads can select an
explicit app/account target. Its nullable `LinkID` is required on the wire;
null requests no-auth access subject to the app's policy. Personality selection
is deprecated upstream: `friendly` and `pragmatic` no longer select a style.
`ConfigRequirements.WindowsSandboxPrivateDesktop` and its helper type are
removed upstream. `AllowedWindowsSandboxImplementations` now uses
`WindowsSandboxImplementation`, which includes `mxc`, instead of
`WindowsSandboxSetupMode`.

## Updating to protocol 0.154.0

Protocol 0.154.0 introduced the following additions. `AccountRateLimitsRead(ctx)` remains
available; low-level `AccountRateLimitsReadWithParams` accepts optional
`protocol.GetAccountRateLimitsParams` capabilities for Luna Reserve and
background reads that exclude reset-credit details. Rate-limit responses expose
nullable `OrdinaryUsageAllowed` and quota `NormalModelSlug` values. A missing
ordinary-usage permission does not imply that usage has recovered.

`protocol.Thread.Originator` identifies the client that created a thread.
`ThreadListOptions.Originators` filters by exact originator on hosted backends;
the local app-server rejects nonempty originator filters. Nil or empty filters
leave originators unrestricted.

The protocol also adds the `configuration_update` response-item variant,
application network requirement types, and MCP tool-discovery errors. Detached
review delivery is deprecated upstream; start a separate thread and request an
inline review instead.

## Updating to protocol 0.153.4

Protocol 0.153.4 introduced low-level RPC for paginated turn
and item history, thread revert, plugin reconciliation, and new realtime,
project, queue, and authentication-recovery notifications.

`AccountUsageRead(ctx)` remains available. Use
`AccountUsageReadWithParams(ctx, &protocol.GetAccountTokenUsageParams{ThreadID: &id})`
for thread-specific usage. `ThreadForkOptions.ExcludeTurns` is supported again.
Low-level resume and turn-start parameters expose the new history and per-turn
options. `Thread.ProjectID` is nullable and always serializes as `projectId`, as
required by the new protocol. Approval requests that omit `kind` decode as
`command`, matching the upstream default for older servers.

Section appearance updates distinguish omission, clearing, and replacement:
leave `ThreadSectionUpdateParams.Appearance` nil to preserve it, assign a pointer
to a nil `*protocol.ThreadSectionAppearance` to clear it, or point to an appearance
value to replace it. Existing section response names remain available.

`CapabilityRootLocation`, `ClientNotification`, `DynamicToolNamespaceTool`,
`LocalShellAction`, and `ReasoningItemReasoningSummary` now use the same raw-preserving union wrappers as
the other discriminated types. Replace direct map assignments with the
corresponding `protocol.New<Type>(value)` constructor, and use `RawJSON()` to
inspect the payload. Known variants validate shared required fields; unknown
future variants continue to round-trip unchanged.

## Migrating older SDK clients

Use [typed protocol unions](docs/rpc.md#protocol-unions) in place of
`interface{}` and prefer the canonical Go names below.

Generated protocol declarations use Go initialisms consistently, including
`MCP`, `OAuth`, `ID`, `URL`, and `JSON`. Older `Mcp...`/`Oauth...` spellings and
`Sanitized...JSON` implementation names remain deprecated aliases for a
migration window. Prefer canonical declarations such as
`protocol.MCPServerOAuthLoginParams` and canonical methods such as
`rpc.Client.MCPServerOAuthLogin`.

Check code that uses unkeyed `Options` literals, implements changed interfaces,
or assigns `StartLogin` to a function variable. `Options` now includes
`CompatibilityPolicy`, and `StartLogin` accepts JSON-marshalable login parameters.
