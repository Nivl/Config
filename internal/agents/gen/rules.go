// Package gen holds the pure generators that turn the shared agent sources
// under shared_config/.agents into per-agent rules files and custom agents.
// Every function takes bytes and returns bytes. Reading and writing files is
// the caller's job.
package gen

import (
	"fmt"
	"regexp"
	"strings"
)

// sectionMarker matches a fragment line that asks for one core section.
var sectionMarker = regexp.MustCompile(`^<!-- agents:section "(.*)" -->$`)

// section is one `## <title>` block of the core rules file.
type section struct {
	// title is the heading text after `## `.
	title string
	// text is the heading line and body, without trailing blank lines or a final newline.
	text string
}

// parseSections splits core into its H2 sections in file order. A `## ` line
// inside a fenced code block is body text. Lines before the first heading are
// not part of any section and are dropped.
func parseSections(core string) []section {
	var out []section
	var cur []string
	title := ""
	inFence := false
	flush := func() {
		if cur == nil {
			return
		}
		out = append(out, section{
			title: title,
			text:  strings.TrimRight(strings.Join(cur, "\n"), "\n"),
		})
	}
	for line := range strings.SplitSeq(core, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
		}
		if !inFence && strings.HasPrefix(line, "## ") {
			flush()
			title = strings.TrimPrefix(line, "## ")
			cur = []string{line}
			continue
		}
		if cur != nil {
			cur = append(cur, line)
		}
	}
	flush()
	return out
}

// Rules renders a fragment. Each line `<!-- agents:section "<H2 title>" -->` is replaced by
// that `## <H2 title>` section of core, verbatim. Core sections the fragment doesn't reference
// are appended in core order. An unknown title is an error.
func Rules(core, fragment []byte) ([]byte, error) {
	sections := parseSections(string(core))
	byTitle := make(map[string]string, len(sections))
	for _, s := range sections {
		byTitle[s.title] = s.text
	}

	used := map[string]bool{}
	var sb strings.Builder
	frag := strings.TrimSuffix(string(fragment), "\n")
	if len(fragment) > 0 {
		for line := range strings.SplitSeq(frag, "\n") {
			m := sectionMarker.FindStringSubmatch(line)
			if m == nil {
				if strings.Contains(line, "agents:section") {
					return nil, fmt.Errorf("parse fragment line %q: malformed agents:section marker", line)
				}
				sb.WriteString(line)
				sb.WriteString("\n")
				continue
			}
			text, ok := byTitle[m[1]]
			if !ok {
				return nil, fmt.Errorf("resolve section %q: not in core", m[1])
			}
			if used[m[1]] {
				return nil, fmt.Errorf("resolve section %q: referenced twice", m[1])
			}
			used[m[1]] = true
			sb.WriteString(text)
			sb.WriteString("\n")
		}
	}

	var rest []string
	for _, s := range sections {
		if !used[s.title] {
			rest = append(rest, s.text)
		}
	}
	if len(rest) > 0 {
		if sb.Len() > 0 && !strings.HasSuffix(sb.String(), "\n\n") {
			sb.WriteString("\n")
		}
		sb.WriteString(strings.Join(rest, "\n\n"))
		sb.WriteString("\n")
	}
	return []byte(sb.String()), nil
}
