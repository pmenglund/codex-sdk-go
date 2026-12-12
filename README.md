# Codex Go SDK

[![Go Reference](https://pkg.go.dev/badge/github.com/pmenglund/codex-sdk-go.svg)](https://pkg.go.dev/github.com/pmenglund/codex-sdk-go)
[![Codecov](https://codecov.io/gh/pmenglund/codex-sdk-go/graph/badge.svg)](https://codecov.io/gh/pmenglund/codex-sdk-go)

Use Codex from Go to ask a question, stream progress, or steer a running task.
The SDK starts a local `codex app-server` process and communicates with it
over JSON-RPC on standard input and output.

## Requirements

- Go 1.26.12 or newer. If you use Go 1.27, use 1.27.5 or newer.
- Codex CLI 0.177.x on your `PATH`, signed in and ready to use. Check the
  version with `codex --version`. The SDK checks the
  [major and minor versions](docs/usage.md#codex-cli-compatibility) at startup.

## Installation

Run this command in your Go module. If you're starting in an empty directory,
create a module first with `go mod init example.com/hello-codex`.

```sh
go get github.com/pmenglund/codex-sdk-go
```

## Quickstart

Save this as `main.go`. A thread holds the conversation. Each call to
`Run` sends a prompt and waits for one turn to finish.

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/pmenglund/codex-sdk-go"
)

func main() {
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	client, err := codex.New(ctx, codex.Options{})
	if err != nil {
		return err
	}
	defer client.Close()

	thread, err := client.StartThread(ctx, codex.ThreadStartOptions{})
	if err != nil {
		return err
	}

	result, err := thread.Run(ctx, "Explain a Go channel in one sentence.", nil)
	if err != nil {
		return err
	}
	fmt.Println(result.FinalResponse)
	return nil
}
```

Run `go run main.go`. You should see a sentence explaining how Go channels
let goroutines communicate.

## Examples

From a checkout of this repository, run `go run ./examples/quickstart` or
replace `quickstart` with another example directory.

| Example | What it shows |
| --- | --- |
| [Quickstart](examples/quickstart) | Send a prompt and print the final answer. |
| [Streaming](examples/streaming) | Print notifications as the turn runs. |
| [Lifecycle](examples/lifecycle) | Check the account, list threads, and fork a conversation. |
| [Structured output](examples/structured_output) | Request a response that matches a JSON Schema. |
| [Approvals](examples/approvals) | Reject approval requests with callbacks. |
| [Low-level RPC](examples/low_level_rpc) | List models using the generated RPC client. |

## Documentation

- [Using the SDK](docs/usage.md) covers threads, streaming, turn control, inputs, and errors.
- [Approvals](docs/approvals.md) explains how to handle requests and wait for a human decision.
- [Low-level RPC](docs/rpc.md) covers transports, notification queues, and protocol types.
- [Go API reference](https://pkg.go.dev/github.com/pmenglund/codex-sdk-go) lists exported types and methods.
- [Contributing](CONTRIBUTING.md) explains how to run tests, measure coverage, and benchmark memory use.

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

For earlier releases and migration examples, see [Upgrading](UPGRADING.md).
For `go fix` commands and manual replacements, see [Migrate deprecated APIs](MIGRATIONS.md).
