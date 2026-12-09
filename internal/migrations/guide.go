package main

import (
	"bytes"
	_ "embed"
	"fmt"
)

//go:embed intro.md
var intro string

func render(groups []group) []byte {
	var b bytes.Buffer
	b.WriteString(intro)
	for _, g := range groups {
		method := "Manual"
		if g.Method == "go_fix" {
			method = "Automatic"
		}
		release := "Unreleased"
		if g.Since != pending {
			release = "Available since " + g.Since
		}
		if g.Removed != "" {
			release += ", removed in " + g.Removed
		}
		fmt.Fprintf(&b, "\n## %s\n\n**%s** · %s\n\n%s\n\n", g.Title, method, release, g.Guidance)
		b.WriteString("| Deprecated API | Replacement |\n| --- | --- |\n")
		for _, m := range g.Symbols {
			to := "See instructions above"
			if m.To != "" {
				to = "`" + m.To + "`"
			}
			fmt.Fprintf(&b, "| `%s` | %s |\n", m.From, to)
		}
	}
	return b.Bytes()
}
