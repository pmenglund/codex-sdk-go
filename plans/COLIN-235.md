# Preserve turn outcomes through shutdown

## Purpose and tracker mapping

COLIN-235 covers RPC delivery, turn outcome classification, real CLI and schema validation, and measuring retained turn history. Follow WORKFLOW.md and PLANS.md.

## Progress

- [x] Demonstrate and fix lost final messages at EOF and contradictory turn completions.
- [x] Exercise the pinned CLI and production schemas on protected main.
- [x] Add and measure a repeatable long-turn benchmark. Verify full and race suites.

## Context and plan of work

rpc/client.go dispatches responses and buffers notifications. Test an orderly close immediately after dispatch, including a reply before the write returns. Drain accepted input at EOF and preserve prompt closure on overflow or unsubscribe. Share the decisions made in TurnHandle.Run with streaming clients. Feed success, interruption, retry, failure and malformed events through both paths.

Reuse the checksum-verified installer, local provider E2E tests and external schema tests. Compare the heap retained by one result after 100 and 10,000 independently decoded deltas with an identical final answer.

## Validation and recovery

From the repository root run go test ./... and go test -race ./..., run the smoke workflow's commands against the pinned CLI, and run the documented benchmark. CI and benchmarks use temporary state and can be rerun independently.

## Decisions, discoveries, and outcome

Three regressions failed before the fix: a queued notification and matched reply both yielded EOF, and an in-progress status yielded success. All three now pass. A shared TurnOutcome classifier preserves structured errors and the existing interrupted status. The full and race suites, vet, Staticcheck, govulncheck and actionlint passed locally. Both model-free E2Es and both external schema tests passed with a fresh schema export from CLI 0.174.0.

The README benchmark command reports total allocations and a live-heap estimate for one result. Three Linux amd64 samples measured about 32–40 kB for 100 deltas and 2.49–2.84 MB for 10,000 deltas. Dedicated replay queue sizing avoids scheduler-dependent overflow. These measurements describe SDK history retention on this workload.

Revision: recorded the initial failures and the measured results after implementation.
