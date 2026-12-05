# Verify RPC reply routing and turn cancellation

Maintain this ExecPlan under `PLANS.md` at the repository root.

## Purpose / Big Picture

Concurrent RPC callers should receive their own results even when responses arrive in a different order or one call is canceled. A client that cancels `TurnHandle.Run` should retain its context error while the SDK tries to interrupt the remote turn. A caller who closes a manual stream should be able to detach without sending an interrupt.

## Tracker Mapping

`WORKFLOW.md` governs this work. This ExecPlan tracks the reply-routing and turn-cancellation coverage changes.

## Progress

- [x] (2026-12-05 19:57Z) Reviewed the existing RPC channel transport, replay transcript, and local Responses provider.
- [x] (2026-12-05 20:00Z) Added the concurrent reply-routing test and passed 50 focused race-detector runs.
- [x] (2026-12-05 20:02Z) Verified the exact rejected interrupt in replay and checked that closing a manual stream sends no interrupt.
- [x] (2026-12-05 20:02Z) Observed the matching interrupted turn in three race-detector runs against the pinned Codex 0.174.0 CLI.
- [x] (2026-12-05 20:02Z) Passed the full local unit, race, and quality checks.

## Surprises & Discoveries

The existing replay transport can close with unused transcript entries. A follow-up write proves that the expected interrupt and its rejection were both consumed. The old live check recorded a write attempt, which did not establish the terminal turn state.

## Decision Log

- Read request IDs and order from the transport's recorded writes. Go goroutine scheduling does not guarantee which live call writes first.
- Reuse the existing loopback Responses provider to hold open an application turn. Observe the terminal state through a separate notification subscription and match both thread and turn IDs.
- Keep the real CLI test under the existing `e2e` build tag and trusted workflow. Use the checksum-verified CLI and synthetic local responses for targeted local verification.

## Outcomes & Retrospective

The RPC test checks both replies against the recorded request IDs and proves the client can still make calls. The unit replay consumes the rejected interrupt and confirms the original context error. A separate replay verifies that closing a manual stream still permits the next write. With the local provider holding the stream open, the real app-server reports the matching turn as interrupted. GitHub records hosted checks on the pull request.

## Context and Orientation

`rpc/client.go` maps each outgoing JSON-RPC request ID to its waiting caller. The channel transport in `rpc/client_test.go` collects writes and lets `testing/synctest` schedule replies deterministically. On local cancellation, `turn_handle.go` sends a separate best-effort `turn/interrupt` and returns the original cancellation error. `turn_handle_test.go` and `test/e2e/thread_archive_test.go` provide the replay and real CLI fixtures.

## Plan of Work

First, add a test in `rpc/client_coverage_test.go` that puts three calls on the wire together, cancels one, then sends the two live replies in reverse write order. Include a late reply for the canceled ID. Verify the RPC error's details and ID, the successful result, and a subsequent call.

Next, have the cancellation replay in `turn_handle_test.go` validate the interrupt IDs and a successful write after the rejection. Use a different handle to test manual stream close. Generalize the existing test provider's response callback so the cancellation test can flush a stream-start event and wait while the SDK cancels the running turn. Subscribe before starting that turn and require `turn/completed` with status `interrupted` for the matching IDs before the deadline.

## Concrete Steps

Run from the repository root with Go 1.26.11 or later. Run the focused RPC and turn tests repeatedly with the race detector. Verify the real cancellation test against the pinned Codex binary with the `e2e` build tag and the local provider, then run the full Go suite, race suite, vet, Staticcheck, govulncheck, installer fixtures, and `git diff --check`.

## Validation and Acceptance

Out-of-order replies route to their original callers. A late reply for a canceled call leaves the two live calls waiting. The pending-call map empties and the client can issue another call. A rejected interrupt still leaves the caller with the exact context error, and closing a manual stream sends no interrupt. A connected app-server reports the matching turn as interrupted while its local model stream is still pending.

## Idempotence and Recovery

Every test uses an isolated client. Replays use in-memory transports. The tagged test starts a temporary app-server and loopback HTTP provider and discards them at cleanup.

## Artifacts and Notes

The following check passed 50 repetitions.

    go test -race -count=50 ./rpc -run '^TestConcurrentCallsReceiveOutOfOrderReplies$'

The two focused turn replays passed 30 race-detector repetitions. Temporary Go overlays showed the cancellation replay fails if the interrupt is skipped and the reply-routing test fails if an RPC error is routed to the wrong ID. The full unit and race suites, linters, vulnerability scan, and installer fixtures passed. The tagged cancellation, provider isolation, and mock-provider archive tests all passed three race-detector runs with the verified CLI.

## Interfaces and Dependencies

Use the existing client APIs, the Go standard library, and the repository's existing real-client test fixture.

Plan revisions. Recorded the reply-routing regression before changing the cancellation tests. Added the replay, isolated app-server, and temporary overlay results after validation.
