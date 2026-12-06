# Exercise RPC framing and protocol decoding with Go fuzz tests

Maintain this ExecPlan under `PLANS.md` at the repository root.

## Purpose / Big Picture

Contributors can check that arbitrary inputs preserve JSON-RPC classification and IDs, respect line limits, preserve supported protocol data, and decode turn notifications, pagination cursors, and schema unions. GitHub runs the same targets nightly and on demand. A failure leaves a downloadable input that can become a permanent regression case.

## Tracker Mapping

`WORKFLOW.md` governs the work. This ExecPlan tracks the fuzz targets and their single PR. No Linear issue was supplied for this task. Prior automatic approval review rejected creating a Linear issue for repository work, so this plan and the PR provide the available tracking.

## Progress

- [x] (2026-12-05 20:51Z) Identified existing request ID, line framing, approval, union, and tool number regressions to seed.
- [x] (2026-12-06 00:34Z) Added all three targets and validated their seed corpora.
- [x] (2026-12-06 00:37Z) Passed the full unit and race suites, followed by 60 seconds of fuzzing per target.
- [x] (2026-12-06 00:37Z) Added the nightly and manual workflow, validated with actionlint, and documented artifact replay.
- [x] (2026-12-06 00:46Z) Added turn notification, pagination cursor, and schema union targets after the follow-up request.
- [x] (2026-12-06 00:51Z) Completed extended fuzzing and validation of all six targets.
- [x] (2026-12-06 02:33Z) Completed an additional 30-minute fuzz run for each of the six targets before merging PR #38.

## Surprises & Discoveries

`ReadLineLimited` panicked on a valid maximum integer byte limit because calculating `maxBytes+1` overflowed. The minimal reproducer is `rpc/testdata/fuzz/FuzzReadLineLimited/max-int-limit`. Running that corpus entry before the fix produced `runtime error: makeslice: cap out of range`. The framing implementation now checks the payload length without adding to the limit.

PR review found that the turn-notification fuzz oracle decoded only the final duplicate JSON field. The production helper uses typed decoding, which retains earlier type errors and handles null differently. The oracle now uses typed decoding for those fields and seeds both duplicate-field cases from the review.

## Decision Log

- Compare JSON-RPC IDs to an independent exact-number decoder. The test uses the SDK's existing treatment of missing and null IDs, as well as its classification of messages containing a recognized method or reply.
- Compare framed lines against a simple first-newline model and verify the unread suffix after successful reads. Vary both the reader buffer and the byte limit.
- Keep a single protocol target with separate inputs for manual command decisions, generated user-input variants, and dynamic tool arguments. Compare raw JSON round trips without converting numbers to floating point.
- Use a matrix job per target so one failure cannot cancel the other fuzzers. Keep the failure log and Go's saved corpus for that target in an artifact.
- Choose 03:17 UTC for the nightly schedule. GitHub's manual workflow dispatch uses the same matrix jobs.
- Expand the same matrix to six jobs for the turn notification, pagination cursor, and schema union targets requested while the extended runs were in progress.
- Keep the turn-notification oracle's JSON field types aligned with `encoding/json`'s duplicate-field and null behavior so these valid test inputs do not create false fuzz failures.

## Outcomes & Retrospective

The first three targets cover message classification and signed request IDs, newline framing and byte limits, and command approval variants, user input variants, and nested tool argument numbers. The maximum-limit framing panic was fixed and its minimal input is permanent corpus data. The user then requested coverage for turn notifications, pagination cursors, and schema unions in the same PR. The expanded unit, race, vet, Staticcheck, govulncheck, and actionlint checks passed. All six targets also passed 30 minutes of fuzzing on PR #38's tested code with no further confirmed regressions.

## Context and Orientation

`rpc/client.go` classifies JSON-RPC messages. `rpc/message.go` implements IDs with a string or signed 64-bit integer. `rpc/transport.go` reads newline-delimited payloads with a configurable maximum. `protocol/manual_types.go` implements command approval decisions and exact dynamic tool argument decoding. Generated unions in `protocol/unions_gen.go` retain unknown variants as raw JSON. Go fuzzing writes minimized failing inputs to `testdata/fuzz/<target>/` in the target's package.

## Plan of Work

Add the parser and framing tests in `rpc/fuzz_test.go`, the protocol target in `protocol/fuzz_test.go`, and turn notification, pagination cursor, and schema union targets in their respective packages. Start with representative cases from the existing unit tests. Capture a minimized input for any confirmed failure and fix the underlying behavior if it is in scope. Add `.github/workflows/fuzz.yml` with nightly and manual triggers, a separate run for each target, and failure artifact uploads. Describe the workflow in `WORKFLOW.md`.

## Concrete Steps

Run these commands from the SDK repository root with the pinned Go toolchain.

    go test ./...
    go test -race ./...
    go test ./rpc -run '^$' -fuzz '^FuzzParseMessage$' -fuzztime=60s
    go test ./rpc -run '^$' -fuzz '^FuzzReadLineLimited$' -fuzztime=60s
    go test ./protocol -run '^$' -fuzz '^FuzzProtocolDecode$' -fuzztime=60s
    go test . -run '^$' -fuzz '^FuzzTurnNotification$' -fuzztime=60s
    go test ./protocol -run '^$' -fuzz '^FuzzThreadItemsListPagination$' -fuzztime=60s
    go test ./internal/codegen -run '^$' -fuzz '^FuzzSchemaUnion$' -fuzztime=60s

Run actionlint, vet, Staticcheck, govulncheck, the installer and release fixtures, and `git diff --check` before opening the PR.

## Validation and Acceptance

Each target runs its seeds during ordinary tests. Each fuzz run passes after any confirmed regression has been fixed. The workflow can run nightly or by manual dispatch and uploads saved failing inputs if a target fails.

## Idempotence and Recovery

Each target uses synthetic in-process inputs. A checked-in regression can be reproduced through ordinary Go tests or by selecting its corpus subtest. Recover nightly failures using the artifact from the corresponding matrix job.

## Artifacts and Notes

`FuzzParseMessage` ran 936,869 executions in 60 seconds, followed by 5,037,380 executions in five minutes. `FuzzReadLineLimited` ran 597,852 executions in 61 seconds, followed by 719,682 in five minutes. `FuzzProtocolDecode` ran 393,852 executions in 61 seconds, followed by 4,476,912 in five minutes. The framing run paused at some points while generating inputs, but it completed successfully. `FuzzTurnNotification` ran 1,541,979 executions in 60 seconds, `FuzzSchemaUnion` ran 744,038 executions in 60 seconds, and `FuzzThreadItemsListPagination` ran 5,929,069 executions in five minutes. All six targets passed. During test development, fuzzing exposed test oracle assumptions about JSON field casing, rejected text, and valid empty property names. Those assumptions were corrected, and no additional production regression was confirmed.

The later 30-minute runs also passed. They exercised 22,438,019 inputs for `FuzzParseMessage`, 22,585,444 for `FuzzReadLineLimited`, 32,541,056 for `FuzzProtocolDecode`, 22,508,890 for `FuzzTurnNotification`, 27,269,108 for `FuzzThreadItemsListPagination`, and 10,239,511 for `FuzzSchemaUnion`. No new failing input was saved.

## Interfaces and Dependencies

Use Go's `testing.F` and standard-library JSON and buffer utilities. The workflow uses the repository's pinned GitHub Actions versions and the Go version from `go.mod`.
