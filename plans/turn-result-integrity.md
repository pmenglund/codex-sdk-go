# Keep turn results scoped to the active turn

Maintain this ExecPlan under `PLANS.md` at the repository root.

## Purpose / Big Picture

Callers can run or control a turn on a shared client without a late event from a previous turn taking over the handle. The result keeps the active turn's items and usage, returns the final assistant answer, and reports an error when the app-server sends a completion without a usable turn.

## Tracker Mapping

`WORKFLOW.md` governs this work. This ExecPlan tracks the three turn behavior fixes. The Linear creation request was blocked by approval review, so the plan serves as the local tracker.

## Progress

- [x] (2026-12-05 05:09Z) Read the current turn and notification paths and checked the message phases in the pinned app-server schema.
- [x] (2026-12-05 05:12Z) Reproduced all three defects with public API replays.
- [x] (2026-12-05 05:16Z) Corrected turn identity, answer selection, and terminal error handling. The focused turn and notification tests passed.
- [x] (2026-12-05 05:18Z) Passed the focused verification, example suite, full unit and race suites, and the local quality checks.

## Surprises & Discoveries

The app-server uses `commentary`, `partial_answer`, and `final_answer` phases. Legacy providers may omit the phase or send null. The RPC client publishes the original JSON even when it cannot decode the typed notification.

The lifecycle example's replay assigned its only item to `turn_fork` while the start and completion messages identified `turn_1`. With the filter in place, the example printed an empty final answer. The fixture now supplies the active turn ID.

## Decision Log

- Keep the ID from `turn/start` authoritative. If the response has no ID, take the first turn ID on an accepted event. Apply the same event filter for `Run`, `Next`, and `Stream`.
- Read thread and turn identifiers independently of the notification body. A bad item, usage record, or completion payload can still carry a usable ID. Events without either ID remain visible.
- Use `final_answer` and legacy phase-less assistant messages for `FinalResponse`. Keep `commentary` and `partial_answer` in the raw items. A partial answer by itself leaves `FinalResponse` empty.
- Preserve the partial result and raw payload in `TurnError` when an in-scope completion cannot be decoded, omits the turn, sends null as the turn, or has no status. Keep accepting a status-bearing turn without a nested ID for older peers.

## Outcomes & Retrospective

The shared consumption path admits only events for the handle's thread and turn, along with global notifications. Public replay tests verify control writes, final-answer extraction, and partial results on malformed completion. All focused and full local checks passed.

## Context and Orientation

`Thread.StartTurn` in `turn_handle.go` subscribes to RPC notifications before it sends the start call. The app-server can emit notifications in between requests and responses. The handle reads notifications through an iterator, and then `Run` accumulates completed items and token usage in a `TurnResult`. `turn.go` decodes common notification payloads and provides the final-answer extractor and terminal error conversion. `rpc.ReplayTransport` reads and validates a deterministic sequence of protocol messages without a live server.

## Plan of Work

Add replay tests alongside the existing turn tests. Return the active ID from the start call, send stale items and usage on the same thread, and exercise stale success and failure separately. Confirm that manual consumption leaves `ID`, `Steer`, and `Interrupt` bound to the active turn. Cover global events and the legacy missing-start-ID path. Replay direct and wrapped items in different phase orders and retain their exact raw JSON. Send malformed, missing, and null completion bodies as valid JSON-RPC envelopes and exercise a malformed completion from another thread.

After recording red results, centralize event admission in the handle's shared read path. Decode only identification fields when routing raw notifications and use the typed payload for aggregation. Extend the final-answer extractor to consider phase in both item shapes. Return a typed turn failure for an invalid completion and document the phase and completion rules in `README.md`.

## Concrete Steps

Run the following commands from the repository root with Go 1.26.11 or later.

    go test -count=1 -run 'Turn|Notification' .
    go test -race -count=10 ./rpc
    go test -count=1 ./examples/...
    go test ./...
    go test -race ./...
    go vet ./...
    staticcheck ./...
    govulncheck ./...
    git diff --check

Check the same installer and release fixtures as the Quality workflow. Keep live tests in the trusted workflow and report tests that require an exported schema or a live CLI.

## Validation and Acceptance

The replay rejects another turn's item, usage, or terminal event even when it came from the same thread. Control writes carry the current turn's ID. Raw commentary and partial answers remain present and a final answer survives subsequent commentary. An active malformed completion returns a partial result and an error matching `ErrTurnFailed`. A different thread's malformed completion has no effect on the active result.

## Idempotence and Recovery

The replay tests use isolated clients and are safe to repeat. If a future protocol changes completion payloads or message phases, update the associated replay and preserve input that the app-server still emits.

## Artifacts and Notes

Before the changes, the replay run observed these failures.

    handle ID after stale item = "previous", want active
    final response = "comment", want "final"
    malformed completion error = <nil>, want TurnError

The legacy and null-phase cases already passed.

After the fixes and the lifecycle replay correction, the turn and notification
replays, all examples, the full unit and race suites, and 10 repetitions of
the RPC race suite passed. Vet, Staticcheck, govulncheck, and the installer and
release fixtures also passed. The two external schema tests skipped because
`CODEX_SCHEMA_TEST_DIR` was unset. The E2E package compiled with the `e2e` tag
and an empty test filter. Live E2E execution belongs to the trusted workflow.

## Interfaces and Dependencies

Keep the existing public `TurnHandle`, `TurnResult`, `TurnStream`, and `TurnError` APIs. Use the standard library's JSON decoding and the existing replay transport.

Plan revisions. Recorded the three failures before changing turn behavior, then added the lifecycle fixture finding and the final local verification results.
