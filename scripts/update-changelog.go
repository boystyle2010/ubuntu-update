//go:build ignore

package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

func repoRoot() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "."
	}
	return filepath.Dir(filepath.Dir(file))
}

func sectionBody(text, header string) (body string, start, end int, found bool) {
	marker := "## [" + header + "]"
	idx := strings.Index(text, marker)
	if idx < 0 {
		return "", 0, 0, false
	}
	nl := strings.IndexByte(text[idx:], '\n')
	if nl < 0 {
		return "", idx, len(text), true
	}
	bodyStart := idx + nl + 1
	end = len(text)
	for off := bodyStart; off < len(text); {
		lineEnd := strings.IndexByte(text[off:], '\n')
		var line string
		var next int
		if lineEnd < 0 {
			line = text[off:]
			next = len(text)
		} else {
			line = text[off : off+lineEnd]
			next = off + lineEnd + 1
		}
		if strings.HasPrefix(line, "## [") {
			if off > bodyStart {
				end = off - 1
			} else {
				end = off
			}
			break
		}
		off = next
	}
	return text[bodyStart:end], idx, end, true
}

// Conventional-commit subjects become changelog lines, grouped like Keep a
// Changelog. File-by-file commits ("Update main.go", "Create x.go"), merges,
// chores and the bot's own release commits are noise and are skipped.
var commitRe = regexp.MustCompile(`^(feat|fix|security|perf|refactor|docs|style|ui)(\([^)]+\))?!?:\s*(.+)$`)
var noiseRe = regexp.MustCompile(`(?i)^(update|create|delete|add|rename|upload)\s+\S+\.\w+$|^merge |^chore`)

var groupOrder = []string{"Added", "Changed", "Fixed", "Security"}

func groupFor(kind string) string {
	switch kind {
	case "feat":
		return "Added"
	case "fix":
		return "Fixed"
	case "security":
		return "Security"
	case "docs":
		return ""
	default:
		return "Changed"
	}
}

func lastTag() string {
	out, err := exec.Command("git", "-C", repoRoot(), "describe", "--tags", "--abbrev=0").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func commitsSinceLastTag() map[string][]string {
	rng := "HEAD"
	if t := lastTag(); t != "" {
		rng = t + "..HEAD"
	}
	out, err := exec.Command("git", "-C", repoRoot(), "log", rng, "--no-merges", "--reverse", "--pretty=format:%s").Output()
	if err != nil {
		return nil
	}
	groups := map[string][]string{}
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || noiseRe.MatchString(line) || strings.Contains(line, "[skip changelog]") {
			continue
		}
		m := commitRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		g := groupFor(m[1])
		text := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(m[3]), "[skip ci]"))
		if g == "" || text == "" || seen[strings.ToLower(text)] {
			continue
		}
		seen[strings.ToLower(text)] = true
		text = strings.ToUpper(text[:1]) + text[1:]
		groups[g] = append(groups[g], text)
	}
	return groups
}

func renderGroups(groups map[string][]string) string {
	var b strings.Builder
	for _, g := range groupOrder {
		items := groups[g]
		if len(items) == 0 {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("### " + g + "\n\n")
		for _, it := range items {
			b.WriteString("- " + it + "\n")
		}
	}
	return strings.TrimSpace(b.String())
}

var versionHeaderRe = regexp.MustCompile(`(?m)^## \[(v\d+\.\d+\.\d+)\] - (\d{4}-\d{2}-\d{2})\s*$`)

func main() {
	version := flag.String("version", "", "New version, e.g. v1.1.0")
	extract := flag.String("extract", "", "Version to extract release notes for")
	flag.Parse()

	changelogPath := filepath.Join(repoRoot(), "CHANGELOG.md")

	if regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(*extract) {
		*extract = "v" + *extract
	}
	if *extract != "" {
		data, err := os.ReadFile(changelogPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "cannot read CHANGELOG.md:", err)
			os.Exit(1)
		}
		body, _, _, found := sectionBody(string(data), *extract)
		if !found {
			fmt.Fprintf(os.Stderr, "No section [%s] found in CHANGELOG.md\n", *extract)
			os.Exit(1)
		}
		fmt.Println(strings.TrimSpace(body))
		return
	}

	if *version == "" {
		fmt.Fprintln(os.Stderr, "--version or --extract is required")
		flag.Usage()
		os.Exit(2)
	}
	if regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(*version) {
		*version = "v" + *version
	}
	if !regexp.MustCompile(`^v\d+\.\d+\.\d+$`).MatchString(*version) {
		fmt.Fprintln(os.Stderr, "Version must be exactly vX.Y.Z")
		os.Exit(1)
	}

	data, err := os.ReadFile(changelogPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "CHANGELOG.md not found")
		os.Exit(1)
	}
	text := string(data)
	today := time.Now().Format("2006-01-02")

	body, start, end, found := sectionBody(text, "Unreleased")
	body = strings.TrimSpace(body)

	// The version already has a hand-written section (e.g. notes written before
	// the release): never add a second one. Only its date is set to today, and
	// anything still under [Unreleased] is refused so nothing gets lost.
	if _, vStart, _, exists := sectionBody(text, *version); exists {
		if body != "" {
			fmt.Fprintf(os.Stderr, "CHANGELOG already has a [%s] section and [Unreleased] is not empty: move the notes into one of them first.\n", *version)
			os.Exit(1)
		}
		lineEnd := strings.IndexByte(text[vStart:], '\n')
		if lineEnd < 0 {
			lineEnd = len(text) - vStart
		}
		text = text[:vStart] + "## [" + *version + "] - " + today + text[vStart+lineEnd:]
		if err := os.WriteFile(changelogPath, []byte(text), 0644); err != nil {
			fmt.Fprintln(os.Stderr, "cannot write CHANGELOG.md:", err)
			os.Exit(1)
		}
		fmt.Printf("CHANGELOG already had [%s]; date set to %s\n", *version, today)
		return
	}

	// [Unreleased] empty: build the notes from conventional commits
	// (feat → Added, fix → Fixed, security → Security, perf/refactor/ui → Changed).
	if body == "" {
		body = renderGroups(commitsSinceLastTag())
	}
	if body == "" {
		fmt.Fprintln(os.Stderr, "Nothing to release: [Unreleased] in CHANGELOG.md is empty and there are no feat:/fix:/security:/perf: commits since the last tag.")
		fmt.Fprintln(os.Stderr, "Write the notes under ## [Unreleased] (### Added / ### Changed / ### Fixed / ### Security) and run the release again.")
		os.Exit(1)
	}

	newSection := "## [" + *version + "] - " + today + "\n\n" + body + "\n"
	if found {
		text = text[:start] + "## [Unreleased]\n\n" + newSection + text[end:]
	} else if m := versionHeaderRe.FindStringIndex(text); m != nil {
		text = text[:m[0]] + "## [Unreleased]\n\n" + newSection + "\n" + text[m[0]:]
	} else {
		text = strings.TrimRight(text, "\n") + "\n\n## [Unreleased]\n\n" + newSection
	}
	text = strings.ReplaceAll(text, "\n\n\n", "\n\n")
	if err := os.WriteFile(changelogPath, []byte(text), 0644); err != nil {
		fmt.Fprintln(os.Stderr, "cannot write CHANGELOG.md:", err)
		os.Exit(1)
	}
	fmt.Printf("Updated CHANGELOG: [%s] - %s\n", *version, today)
}
