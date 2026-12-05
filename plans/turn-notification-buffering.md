# Protect turn notification buffers from unrelated threads

Maintain this ExecPlan under `PLANS.md` at the repository root.

## Purpose / Big Picture

A turn handle subscribes before its start request so early events can reach the caller. Events from other threads should never occupy that handle's bounded queue. Callers should still see events for the active turn and global updates, and a backlog of relevant events must still surface as notification overflow.

## Tracker Mapping

`WORKFLOW.md` governs this change. This ExecPlan tracks the remaining turn-routing change and its regression tests.

## Progress

- [x] (2026-12-05 20:36Z) Compared the routing review with current main and identified pre-enqueue thread filtering as the outstanding routing change.
- [x] (2026-12-05 20:38Z) Reproduced cross-thread overflow using the public turn API. The matching-thread case passed before the fix.
- [x] (2026-12-05 20:40Z) Filtered thread-scoped subscriptions before enqueue and verified the existing unfiltered API.
- [x] (2026-12-05 20:42Z) Verified that a handle learns a missing ID only from a matching start event.
- [x] (2026-12-05 20:42Z) Passed local unit, race, and quality checks and the targeted real app-server tests.

## Surprises & Discoveries

The earlier turn-result changes pin the active turn ID when the start reply has one, decode routing identifiers independently of full notification payloads, reject malformed completions for the active turn, and exclude commentary from the final answer. Thread filtering still runs only after notifications consume queue capacity. With no ID in the start reply, a stale item can become the handle's first known turn ID before the new turn starts.

## Decision Log

- Keep the early subscription and add a thread-specific subscription to the RPC client. The existing unfiltered subscription remains available.
- Read only the routing thread ID for fan-out. Other fields in the notification may fail method-specific decoding while the thread ID remains recoverable. Absent, null, and empty thread IDs are global for a thread-filtered queue.
- Keep turn-ID checks in the handle so the start response stays authoritative. If the response omits the ID, use a `turn/started` event scoped to the same thread and skip notifications carrying a turn ID until then.

## Outcomes & Retrospective

The unrelated-thread replay now completes, including its early item, typed login failure, and global event. The matching-thread replay still overflows and sends the expected interrupt. The missing-ID replay skips stale turn items and completions, then learns the active ID from its start event. GitHub records the hosted checks on the pull request.

## Context and Orientation

`turn_handle.go` creates a bounded notification subscription and sends `turn/start`. `rpc/client.go` parses notifications and publishes them to subscribers. Before this change it offers every notification to every queue, even though the turn handle discards events from other threads later. `rpc.ReplayTransport` can deliver a sequence of notifications between the start request and its response to reproduce the queue behavior deterministically.

## Plan of Work

First, add public API replay tests in `turn_result_replay_test.go` that deliver 65 deltas before the start response. The unrelated-thread replay also emits an early active item, a server login failure on each thread, and a global account update. It must complete normally after the fix. The matching-thread replay must return the existing overflow error and send the exact interrupt for the active turn.

Add a thread-aware subscription in `rpc/client.go`. Extract the thread ID separately from method-specific decoding and exclude unrelated traffic before offering it to a thread-filtered queue. Use that subscription in `Thread.StartTurn`. A low-level test verifies that an unfiltered subscriber receives the original traffic.

Replay a stale item and completion before the matching start event when the start reply contains no ID. Keep global updates visible and wait to learn the turn ID until the matching start event. Also replay an older completion buffered before a start reply that does contain an ID.

## Concrete Steps

Run the focused turn replay first from the repository root. After the fix, repeat the focused tests with the race detector. Run the full Go suite, the race suite, vet, Staticcheck, govulncheck, installer and release fixtures, and `git diff --check`. Use the workspace's pinned production schema export for the code generator tests.

## Validation and Acceptance

Another thread's burst leaves the turn able to receive and return its own result. Its early item is present, and the global update still arrives. The same burst on the active thread produces `ErrNotificationOverflow` and an interrupt for the active turn. Unfiltered subscribers continue to receive notifications from every thread.

## Idempotence and Recovery

The tests use an in-memory replay and create a fresh client for each case. They do not require a live CLI or credentials.

## Artifacts and Notes

Before the fix, the unrelated-thread replay returned `notification subscription overflow (capacity 64)`. The matching-thread replay returned the expected overflow and sent its interrupt.

The missing-ID replay returned the previous turn's item and set the handle ID to `previous` before it received the active turn's start event.

The focused regressions passed 40 repetitions under the race detector. The full unit and race suites passed with the production schema export loaded. Vet, Staticcheck, govulncheck, and installer and release fixtures passed. The real cancellation and mock-provider archive tests passed three repetitions under the race detector against the pinned Codex 0.174.0 CLI.

## Interfaces and Dependencies

Keep the public turn APIs and the existing RPC subscription signature. Add `Client.SubscribeThreadNotifications(threadID string, buffer int) *NotificationIterator` using the existing bounded notification queues and standard-library JSON decoding.

Plan revisions. Recorded the initial failing replay before adding thread-aware subscriptions. Added the missing-start-ID case and recorded local verification after both fixes.
