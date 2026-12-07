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

// Chỉ lấy các commit chính (feat / fix / security / perf), bỏ qua hoàn toàn "Update xxx.go"
var highlightCommitRe = regexp.MustCompile(`^(feat|fix|security|perf)(\([^)]+\))?:\s*(.+)$`)

func majorHighlightsSinceLastTag() []string {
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
		if m := highlightCommitRe.FindStringSubmatch(line); m != nil {
			entries = append(entries, strings.TrimSpace(m[3]))
		}
	}
	if len(entries) > 15 {
		entries = entries[:15]
	}
	return entries
}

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

	// Nếu [Unreleased] trống: chỉ lấy các commit chính (feat/fix/security/perf),
	// không có thì ghi gọn 1 dòng Release — tuyệt đối không ghi từng file commit.
	if body == "" {
		highlights := majorHighlightsSinceLastTag()
		if len(highlights) > 0 {
			var b strings.Builder
			b.WriteString("### Changed\n\n")
			for _, h := range highlights {
				b.WriteString("- " + h + "\n")
			}
			body = strings.TrimSpace(b.String())
		} else {
			body = fmt.Sprintf("### Changed\n\n- Release %s", *version)
		}
	}

	newSection := "## [" + *version + "] - " + today + "\n\n" + body + "\n"
	if found {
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
