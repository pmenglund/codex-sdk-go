# Let app-server approvals wait without occupying request workers

Maintain this ExecPlan under `PLANS.md` at the repository root.

## Purpose / Big Picture

An application sharing one client across several Codex threads can collect all pending approvals before asking people for decisions. The fifth command approval must reach the application while all four earlier decisions remain pending. Once the application answers, Codex receives one reply for each original request ID.

## Tracker Mapping

`WORKFLOW.md` governs this standalone Linear issue. The work is tracked in COLIN-233 and originates in GitHub issue #29. There are no child tasks. [Linear](https://linear.app/bothnia/issue/COLIN-233/allow-deferred-app-server-approval-replies) · [GitHub](https://github.com/pmenglund/codex-sdk-go/issues/29)

## Progress

- [x] (2026-12-04 21:54Z) Confirmed the issue, updated to merged main, and selected a bounded deferral API.
- [x] (2026-12-04 21:56Z) Reproduced worker starvation with five synchronous callbacks. The test received four of five proposals while decisions were pending.
- [x] (2026-12-04 22:00Z) Implemented typed deferred completion with cancellation and a separate limit. The focused lifecycle tests pass.
- [x] (2026-12-04 22:00Z) Documented usage for high-level and low-level clients.
- [x] (2026-12-04 22:01Z) Passed the full local quality gate and 50 repetitions of the focused tests.

## Surprises & Discoveries

A Codex `serverRequest/resolved` notification can arrive before a worker reaches the request. Its generated notification type stores IDs in an interface. Read the notification ID from the original JSON using `rpc.RequestID` to retain the distinction between large integers and strings.

The public GoDoc test also checks exported methods on unexported receiver types. The internal deferral error implements `Error` with the same GoDoc convention as other methods in `rpc`.

## Decision Log

- Decision. A callback returns `rpc.DeferServerResponse` constructed with a function that supplies the final typed reply. The RPC client starts that function after reserving a slot. The same callback signatures support immediate replies and the high-level `codex.ServerRequestCallbacks` API. The SDK can also reject excess deferrals before the app publishes a prompt.
- Decision. Separate the limit on deferred functions from the request queue and worker counts. Default to 64 deferred functions per client and use the existing busy error code when the limit is reached.
- Decision. Track inbound request lifetimes from receipt through reply. Give deferred work a per-request context tied to both connection shutdown and server resolution. Keep synchronous callback contexts tied to the connection as before. A request already handed to the serialized writer can race with server resolution.
- Decision. Return the typed zero result and the deferral signal together. A callback can return them directly, and the compiler checks that the resolver produces the callback's response type.

## Outcomes & Retrospective

All five proposals reach the app before any decision, and out-of-order replies keep their original IDs. Tests also cover the high-level callback, deferred admission, client disconnects, server resolution before and after dispatch, and resolver errors and panics. Local validation passed. GitHub records the hosted checks on the follow-up pull request.

## Context and Orientation

`rpc/client.go` reads JSON-RPC envelopes, which identify requests by string or integer ID. A bounded queue feeds four workers by default. Each worker calls `dispatchServerRequest` in `rpc/server_requests_gen.go` and sends the callback result through the client's single writer. Waiting for a human decision in that callback occupies the worker. `request_callbacks.go` provides the usual high-level callbacks, which route into these same workers. The existing `rpc/client_test.go` transport records replies in memory and cooperates with Go's deterministic `testing/synctest` scheduler.

## Plan of Work

First, exercise five independent command-approval requests against the real RPC client in `rpc/deferred_response_test.go`. Have each callback report its proposal and wait on a decision channel. Observe that the fifth cannot be collected.

Next, implement `rpc.DeferServerResponse` in `rpc/deferred_response.go`. Let the request worker recognize the returned deferral signal through generated handler error wrappers. Admit deferrals into a separate bounded set, launch each admitted resolver, and release the dispatch worker. Use the original request ID for the eventual result or classified handler error. Run deferred callbacks through the same panic containment as synchronous ones.

Update `rpc/client.go` to register inbound requests before enqueueing them. Cancel the corresponding context on `serverRequest/resolved`, and let connection shutdown cancel all inherited contexts. Clear the registration at the end of each request and when closing the connection. Route writes through the existing connection-scoped writer so resolution of one request cannot interrupt a partially written JSON-RPC frame.

Finally, update the regression to use the deferral API and assert that all five proposals arrive and every original ID receives its own response. Extend tests to cover overload, cancellation, and resolver failures. Document a safe approval flow in `README.md` and link it from the SDK package documentation.

## Concrete Steps

From the repository root with Go 1.26.11 or later, run the focused tests, the full suite, and the race detector.

    go test ./rpc -run 'TestDeferredServerResponse' -count=1
    go test ./...
    go test -race ./...
    go vet ./...
    staticcheck ./...
    govulncheck ./...
    git diff --check

Run the installer and release fixtures listed by `.github/workflows/tests.yml`. Open a follow-up pull request targeting main with `Closes #29` and the Linear issue. Check both Go CI jobs and Codecov.

## Validation and Acceptance

The five-request test reproduces worker starvation with synchronous waiting and passes when each callback returns a deferral. All five requests may stay pending together. They can complete out of order, including with a large integer ID and a string ID with the same digits. A full deferred set returns the busy error without running its resolver. Closing the client or receiving a matching resolution notification cancels the affected resolver without sending its late decision. An ordinary immediate callback still replies while the deferred set is full.

## Idempotence and Recovery

Each test creates its own transport and client. Run the commands repeatedly without a live Codex process or credentials. A request is admitted once, sends at most one reply, and releases its slot when the resolver returns. Applications must honor the resolver context while waiting for a decision. If the change needs to be reverted, revert the pull request on main.

## Artifacts and Notes

The synchronous version of `TestDeferredServerResponseReleasesDispatchWorkers` failed with this output.

    received 4 of 5 proposals while decisions were pending

With the deferred callback, the focused tests passed 50 consecutive runs. The full Go suite, race detector, vet, Staticcheck, govulncheck, installer and release fixtures, formatting, and diff checks passed.

## Interfaces and Dependencies

Use the Go standard library for contexts, channels, and goroutines. Expose these additions in `rpc`.

    func DeferServerResponse[T any](resolve func(context.Context) (T, error)) (T, error)

`rpc.ClientOptions.MaxDeferredServerRequests` configures the deferred limit. Zero selects 64 and negative values fail validation. Existing handlers return the same response types and errors.

Plan revisions. Recorded the failing regression before implementing the deferred API. Matched the helper's return values to the callback signature so callers get compile-time response type checks. Recorded the successful local gate before opening the pull request.
