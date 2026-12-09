# Update the SDK to Codex 0.175.0

## Purpose / Big Picture

Publish Go bindings for the stable Codex 0.175.0 app-server protocol. Existing callers should retain their current request signatures and wire behavior wherever the stable schema permits.

## Tracker Mapping

[COLIN-239](https://linear.app/bothnia/issue/COLIN-239/update-codex-sdk-go-protocol-and-release-to-codex-01750) tracks generation, compatibility, verification and publication.

## Progress

- [x] Verified the release tag, SDK version, four official archive digests, Rust 1.99.1 pin and protected base. Created the release branch from clean main at `931eae9416d989654fb041186eb2a5e05df60886`.
- [x] Compared the stable schemas and reviewed changes to unions and opaque types.
- [x] Verified the generated API changes using the official CLI schema. Added the decoder, compatibility tests, CLI metadata and README migration notes.
- [x] Passed two source generations and the complete updater gate on Go 1.26.11. Go 1.27.4 passed vet, unit and race tests and govulncheck. Seven credential-free official CLI tests passed under the race detector. All nine generated files match the official CLI preview.
- [x] Addressed architecture and QA review. The schema loader checks the reviewed defaults and Go tests cover the public notification union.
- [x] [PR #44](https://github.com/pmenglund/codex-sdk-go/pull/44) merged through protection. All seven [Release jobs](https://github.com/pmenglund/codex-sdk-go/actions/runs/48362394671) passed, including credentialed E2E and publication. Verified the annotated tag against the tested merge.

## Surprises & Discoveries

The two official stable exports have the same request methods. The new notification carries a string or int64 request ID. The stable request inventory still omits `thread/sample`. Rate-limit reads already supported optional parameters. The ordinary generator initially lost the rate-limit response declaration and produced opaque fields for the spend unit and sample ID.

## Decision Log

- Use SDK version 0.175.0. The highest published SDK tag is v0.174.0 and the new stable upstream tag resolves to `e238de1bcd1053af0d24da373a37391f5dd4df63`.
- Reviewed 519 unique unions in each export. Five canonical entries changed. Three forms of the server notification envelope add the sample delta. The client request envelope and nullable rate-limit params retain their variants and acquire the updated embedded definitions. Approve the new aggregate `decc35fe69f19ebed81245471c106570b11498e588ae4dc8a181b4b994877586`.
- Keep the sample request ID as validated raw JSON. Generate optional typed pointers for the spend unit and local-session policy so omitted defaults remain distinguishable from explicit values. The revised generator preserves all 103 opaque entries and their existing digest.

## Outcomes & Retrospective

The SDK exposes the new notification and optional fields. Source and official CLI exports match byte for byte. The release workflow published [v0.175.0](https://github.com/pmenglund/codex-sdk-go/tree/v0.175.0). GitHub reported annotated tag object `2e2cb25a019e4d6b02f52d48913949a350c4da8c`. Its peeled commit, the release run’s head SHA and the protected PR merge all matched `ae912b7173e760b6c403943ee7f3d2e0c972658d`. The active tag ruleset prohibits deletion and rewrites of v* tags and has no bypass actors.

## Context and Orientation

`internal/codegen` exports the upstream Rust CLI schema and generates the public `protocol` and `rpc` packages. The repository tracks official CLI digests in `.github/codex` and the independent SDK version in `.github/sdk-version`. Compare the previous complete release plan in `plans/update-codex-protocol-rust-v0.174.0.md`.

## Plan of Work

Compare the stable CLI exports for 0.174.0 and 0.175.0. Investigate sample streaming, rate limits and config requirements if present. Review changed schema unions and opaque inventory entries before approving any digest. Preserve existing callable APIs and add regression tests for wire shapes and dispatch. Update migration notes to reflect the actual exported Go changes. Run the release updater and review the finished diff before the protected PR.

## Concrete Steps

1. Run the bundled updater on the release branch with Rust 1.99.1 and the verified upstream checkout. Reuse the Cargo build cache. On repeats, classify every dirty path before using `--allow-dirty`.
2. Compare changed inventory entries and source headers, update the matching handwritten types and generator, and run focused protocol and RPC tests. Validate official archive checksums and installed CLI version.
3. Run the complete updater, `.github/scripts/sdk-release-tag.sh` and `.github/scripts/validate-release-tag.sh`. Exercise the official CLI through the repository’s offline integration tests and check both supported Go series.
4. Address independent review findings. Stage the reviewed paths, open a protected PR, monitor checks and merge. Follow the Release workflow through E2E and tag publication.

## Validation and Acceptance

Two generations must match. All generated source headers must refer to the selected commit. Production schema coverage, metadata fixtures, formatting, vet, unit and race tests, Staticcheck and govulncheck must pass. Verify required Go 1.26, Go 1.27 and Coverage report checks. Confirm that the published annotated v0.175.0 tag resolves to the merge tested by Release.

## Idempotence and Recovery

Keep inventories, builds and diagnostic logs outside the repository. Resume on the feature branch after reviewing dirty paths. For a failed publication, retain the unpublished SDK version and retry the exact gated candidate or the protected corrective merge.

## Artifacts and Notes

[Upstream release](https://github.com/openai/codex/releases/tag/rust-v0.175.0). GitHub advertises SHA-256 `256570f8e2078e860bf28b03edd0f4494f30423a7ac87dfd6c4ea1263b263c3d` for the macOS arm64 CLI used for local comparison.

Architecture review found that an upstream scalar default could change without affecting the union inventory. The loader now verifies the optional boolean defaults to true and the optional spend-unit reference defaults to credit. A change stops generation with an error. Fixtures exercise accepted and rejected schemas. QA requested direct coverage of the public server-notification union. Its test checks the discriminator, exact request ID on round trip and rejection of a missing params object.

## Interfaces and Dependencies

Keep package boundaries and Go dependencies unless the stable schema requires an implementation change. CI verifies Go 1.26.11 and 1.27.4.
