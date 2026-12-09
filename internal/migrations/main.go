// Command migrations checks the SDK deprecation inventory and renders its guide.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	registryPath = "internal/migrations/registry.json"
	guidePath    = "MIGRATIONS.md"
	pending      = "unreleased"
)

type mapping struct {
	From string `json:"from"`
	To   string `json:"to,omitempty"`
}

type group struct {
	Title    string    `json:"title"`
	Method   string    `json:"method"`
	Since    string    `json:"available_since"`
	Removed  string    `json:"removed_in,omitempty"`
	Guidance string    `json:"guidance"`
	Symbols  []mapping `json:"symbols"`
}

func parseRegistry(data []byte) ([]group, error) {
	var groups []group
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&groups); err != nil {
		return nil, fmt.Errorf("%s: %w", registryPath, err)
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("%s: unexpected trailing content", registryPath)
	}
	return groups, nil
}

func main() {
	write := flag.Bool("write", false, "regenerate MIGRATIONS.md")
	check := flag.Bool("check", false, "verify the checked-in migration guide")
	base := flag.String("base", "", "compare with this PR base commit")
	release := flag.Bool("release", false, "require all migrations to have an SDK version")
	flag.Parse()
	if *write == *check || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*write, *base, *release, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(write bool, base string, release bool, out io.Writer) error {
	data, err := os.ReadFile(registryPath)
	if err != nil {
		return err
	}
	groups, err := parseRegistry(data)
	if err != nil {
		return err
	}
	api := inventory{}
	for _, dir := range []string{".", "protocol", "rpc"} {
		if err := api.scan(dir); err != nil {
			return err
		}
	}
	if err := validate(groups, api); err != nil {
		return err
	}
	versionData, err := os.ReadFile(".github/sdk-version")
	if err != nil {
		return err
	}
	version := "v" + strings.TrimSpace(string(versionData))
	if !validTag(version) {
		return fmt.Errorf("invalid SDK version %s", version)
	}
	tags, err := releaseTags()
	if err != nil {
		return err
	}
	previous, err := baseRegistry(base)
	if err != nil {
		return err
	}
	if base != "" && len(tags) == 0 {
		return fmt.Errorf("no published SDK tags found, fetch complete history before checking a pull request")
	}
	if err := checkHistory(groups, previous, tags, version, release || (!tags[version] && len(tags) > 0)); err != nil {
		return err
	}
	for _, g := range groups {
		if g.Removed == "" && tags.due(g.Since) {
			fmt.Fprintf(out, "Review for removal: %s (since %s). Retain until explicitly approved.\n", g.Title, g.Since)
			for _, m := range g.Symbols {
				fmt.Fprintln(out, " ", m.From)
			}
		}
	}
	return checkGuide(guidePath, render(groups), write)
}

func checkGuide(path string, guide []byte, write bool) error {
	if write {
		return os.WriteFile(path, guide, 0644)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, guide) {
		return fmt.Errorf("%s is stale, run go run ./internal/migrations -write", path)
	}
	return nil
}
