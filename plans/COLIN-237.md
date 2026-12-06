# Summary-only turn results

## Purpose and context

COLIN-237 adds an opt-in blocking API for callers that need the final response, status, timestamps and usage. Retaining every delta and completed command can make a small final answer keep megabytes of history alive.

## Plan of work and progress

- [x] Replay identical successful and failed turns through both public APIs and verify their result fields and error details.
- [x] Share the existing run loop and make history retention optional. Skip extracting raw JSON from typed non-message items in summary mode.
- [x] Benchmark full and summary results with small and large delta and command workloads. Document the API and verify the full and race suites.

## Validation and recovery

Run the replay tests first, then the full suite, race detector and README benchmark. All inputs are local and repeatable. The change is additive and can be reverted independently of the underlying turn loop.

## Decision log

Use the turn delivery branch as the base because it contains the shared outcome classifier and benchmark. Preserve terminal error payloads so callers can still diagnose failures.

## Outcomes

The five initial parity cases each retained seven notifications and three items. With summary aggregation in place, those cases preserve the final answer, timestamps, usage and terminal outcome with both history slices nil. The full and race suites, vet, Staticcheck, and a real CLI turn using a local mock provider passed.

On Linux amd64 with Go 1.26.11, three runs with eight results per sample measured 184 retained bytes per summary for all four workloads. Full results retained approximately 2.52 MB for 10,000 deltas and 3.94 MB for 32 command outputs of 32 KiB each. The measurement covers a short final answer and excludes peak memory during decoding.
