package main

import (
	"cmp"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

var stable = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func validTag(s string) bool { return stable.MatchString(s) }

// compare orders canonical SDK tags numerically, even for large components.
func compare(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range x {
		if n := cmp.Compare(len(x[i]), len(y[i])); n != 0 {
			return n
		}
		if n := strings.Compare(x[i], y[i]); n != 0 {
			return n
		}
	}
	return 0
}

type releases map[string]bool

func published(tags []string) releases {
	r := releases{}
	for _, tag := range tags {
		if validTag(tag) {
			r[tag] = true
		}
	}
	return r
}

func (r releases) due(start string) bool {
	if !r[start] {
		return false
	}
	lines := map[string]bool{}
	for tag := range r {
		if compare(tag, start) >= 0 {
			lines[tag[:strings.LastIndexByte(tag, '.')]] = true
		}
	}
	return len(lines) >= 3
}

// Only annotated SDK releases reachable from this checkout count. The
// candidate version is not a release until the protected workflow tags it.
func releaseTags() (releases, error) {
	out, err := exec.Command("git", "tag", "--merged", "HEAD", "--format=%(if:equals=tag)%(objecttype)%(then)%(refname:short)%(end)", "--list", "v*").Output()
	if err != nil {
		return nil, fmt.Errorf("list published SDK tags: %w", err)
	}
	return published(strings.Fields(string(out))), nil
}

func baseRegistry(base string) ([]group, error) {
	if base == "" {
		return nil, nil
	}
	// The first PR introducing this check has no registry in its base.
	out, err := exec.Command("git", "ls-tree", "--name-only", base, "--", registryPath).Output()
	if err != nil {
		return nil, fmt.Errorf("read base tree %s: %w", base, err)
	}
	if len(out) == 0 {
		return []group{}, nil
	}
	data, err := exec.Command("git", "show", base+":"+registryPath).Output()
	if err != nil {
		return nil, fmt.Errorf("read base registry: %w", err)
	}
	return parseRegistry(data)
}

func checkHistory(groups, base []group, tags releases, version string, release bool) error {
	current := map[string]group{}
	for _, g := range groups {
		if g.Since == pending {
			if release {
				return fmt.Errorf("%s: assign pending migrations to %s before release", g.Title, version)
			}
		} else if !tags[g.Since] && (g.Since != version || !release) {
			return fmt.Errorf("%s: unknown first release %s, fetch SDK tags", g.Title, g.Since)
		}
		if g.Removed != "" && !tags[g.Removed] && (g.Removed != version || !release) {
			return fmt.Errorf("%s: unknown removal release %s", g.Title, g.Removed)
		}
		for _, m := range g.Symbols {
			current[m.From] = g
		}
	}
	for _, old := range base {
		for _, m := range old.Symbols {
			g, ok := current[m.From]
			if !ok {
				return fmt.Errorf("%s: keep migration history and record approved removals with removed_in", m.From)
			}
			if old.Since != pending && old.Since != g.Since {
				return fmt.Errorf("%s: cannot change first release %s", m.From, old.Since)
			}
			if old.Since == pending && g.Since != pending && (!release || g.Since != version) {
				return fmt.Errorf("%s: cannot backdate pending migration", m.From)
			}
			if old.Removed != g.Removed && (old.Removed != "" || !release || g.Removed != version || !tags.due(old.Since)) {
				return fmt.Errorf("%s: invalid removal before three published minor versions or outside release", m.From)
			}
			delete(current, m.From)
		}
	}
	// When comparing a PR, new symbols cannot borrow an older group's clock.
	if base != nil {
		for symbol, g := range current {
			if g.Removed != "" || (g.Since != pending && (!release || g.Since != version)) {
				return fmt.Errorf("%s: new migrations must start unreleased or in this release", symbol)
			}
		}
	}
	return nil
}
