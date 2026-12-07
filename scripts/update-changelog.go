// Command update-changelog automatically updates CHANGELOG.md when releasing
// (used in release.yml).
//
//   - go run scripts/update-changelog.go --version v1.1.0
//     Turn the [Unreleased] section into [v1.1.0] - YYYY-MM-DD.
//     If [Unreleased] is empty / has no content, generate a new section from
//     git log since the most recent tag.
//   - go run scripts/update-changelog.go --extract v1.1.0
//     Print exactly that version's section (for release notes via GitHub API).
//
// CHANGELOG format follows Keep a Changelog: # Changelog, ## [Unreleased],
// ## [vX.Y.Z] - date.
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

// repoRoot returns the repo root (the parent of the directory holding this file).
func repoRoot() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "."
	}
	return filepath.Dir(filepath.Dir(file))
}

// sectionBody returns the body of the "## [header]" section in text (the text
// after the header line, up to the next "## [" header or the end of the file),
// and the byte offsets of the section start and body end.
func sectionBody(text, header string) (body string, start, end int, found bool) {
	marker := "## [" + header + "]"
	idx := strings.Index(text, marker)
	if idx < 0 {
		return "", 0, 0, false
	}
	// End of the header line.
	nl := strings.IndexByte(text[idx:], '\n')
	if nl < 0 {
		return "", idx, len(text), true
	}
	bodyStart := idx + nl + 1
	// Next "## [" header after the body start. Like the Python regex
	// "(.*?)(?=\n## \[|\Z)", the body ends just before the newline that
	// precedes the next header, so the remaining text keeps that newline.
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

func gitLogSinceLastTag() []string {
	root := repoRoot()
	last := ""
	if out, err := exec.Command("git", "-C", root, "describe", "--tags", "--abbrev=0").Output(); err == nil {
		last = strings.TrimSpace(string(out))
	}
	rng := "HEAD"
	if last != "" {
		rng = last + "..HEAD"
	}
	out, err := exec.Command("git", "-C", root, "log", rng, "--pretty=format:%s").Output()
	if err != nil {
		return nil
	}
	var entries []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "chore(release):") || strings.HasPrefix(line, "Merge ") {
			continue
		}
		entries = append(entries, line)
	}
	if len(entries) > 30 {
		entries = entries[:30]
	}
	return entries
}

func main() {
	version := flag.String("version", "", "New version, e.g. v1.1.0 (to update CHANGELOG)")
	extract := flag.String("extract", "", "Version to get notes for, e.g. v1.1.0")
	flag.Parse()

	changelogPath := filepath.Join(repoRoot(), "CHANGELOG.md")

	// Accept "0.1.0" without the "v" — normalize to "v0.1.0" (same as release.yml).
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
	if body == "" {
		entries := gitLogSinceLastTag()
		if len(entries) > 0 {
			var b strings.Builder
			b.WriteString("### Changed\n\n")
			for _, e := range entries {
				b.WriteString("- " + e + "\n")
			}
			body = strings.TrimSpace(b.String())
		} else {
			body = "### Changed\n\n- (See git log)"
		}
	}
	newSection := "## [" + *version + "] - " + today + "\n\n" + body + "\n"
	if found {
		// Replace [Unreleased] with the new version, then re-insert an empty
		// [Unreleased] right BEFORE the new version (after the intro).
		text = text[:start] + "## [Unreleased]\n\n" + newSection + text[end:]
	} else {
		text = strings.TrimRight(text, "\n") + "\n\n" + newSection
	}
	if err := os.WriteFile(changelogPath, []byte(text), 0644); err != nil {
		fmt.Fprintln(os.Stderr, "cannot write CHANGELOG.md:", err)
		os.Exit(1)
	}
	fmt.Printf("Updated CHANGELOG: [%s] - %s\n", *version, today)
}
