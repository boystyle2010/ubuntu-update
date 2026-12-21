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

func previousTag(skip string) string {
	out, err := exec.Command("git", "-C", repoRoot(), "tag", "--sort=-v:refname").Output()
	if err != nil {
		return ""
	}
	for _, t := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		t = strings.TrimSpace(t)
		if t != "" && t != skip {
			return t
		}
	}
	return ""
}

func commitsSinceLastTag() map[string][]string {
	rng := "HEAD"
	if t := previousTag(""); t != "" {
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

func dockerfileFacts() (goVer, goImage, ubuntuImage string) {
	b, err := os.ReadFile(filepath.Join(repoRoot(), "Dockerfile"))
	if err != nil {
		return "1.27", "golang:1.27", "ubuntu:26.04"
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "FROM golang:") && goImage == "" {
			goImage = strings.TrimPrefix(strings.Fields(line)[1], "")
			goVer = strings.TrimPrefix(strings.Split(goImage, ":")[1], "")
			goVer = strings.Split(goVer, "-")[0]
		}
		if strings.HasPrefix(line, "FROM ubuntu:") {
			ubuntuImage = strings.Fields(line)[1]
		}
	}
	if goVer == "" {
		goVer = "1.27"
	}
	if goImage == "" {
		goImage = "golang:" + goVer
	}
	if ubuntuImage == "" {
		ubuntuImage = "ubuntu:26.04"
	}
	return goVer, goImage, ubuntuImage
}

func directModules() []string {
	cmd := exec.Command("go", "list", "-m", "-f", "{{if and (not .Main) (not .Indirect)}}{{.Path}} {{.Version}}{{end}}", "all")
	cmd.Dir = repoRoot()
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var mods []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			mods = append(mods, line)
		}
	}
	return mods
}

func changeLines(body string) []string {
	kind := "Update"
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "### ") {
			k := strings.TrimSpace(strings.TrimPrefix(line, "### "))
			switch {
			case strings.HasPrefix(k, "Added"), strings.HasPrefix(k, "Changed"), strings.HasPrefix(k, "Fixed"), strings.HasPrefix(k, "Security"):
				kind = strings.Fields(k)[0]
			case strings.Contains(k, "What's Changed"):
				kind = "Update"
			}
			continue
		}
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		text := strings.TrimSpace(strings.TrimPrefix(line, "- "))
		if text == "" || strings.HasPrefix(text, "**Docker Image") || strings.HasPrefix(text, "**Supported") || strings.HasPrefix(text, "**Go ") || strings.HasPrefix(text, "**Ubuntu ") || strings.HasPrefix(text, "**Image Tag") || strings.HasPrefix(text, "**Latest Tag") {
			continue
		}
		item := text
		if !strings.HasPrefix(text, "**") {
			item = "**" + kind + ":** " + text
		}
		if seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, "- "+item)
	}
	return out
}

func releaseBlock(version, prev, today, image, digest, changes string) string {
	bare := strings.TrimPrefix(version, "v")
	goVer, goImage, ubuntuImage := dockerfileFacts()
	if prev == "" {
		prev = "previous"
	}
	if !strings.HasPrefix(prev, "v") && prev != "previous" {
		prev = "v" + prev
	}
	if digest == "" {
		digest = "sha256:pending"
	}
	if image == "" {
		image = "ghcr.io/boystyle2010/ubuntu-update"
	}
	mods := directModules()
	modLine := "none *(standard library only)*"
	if len(mods) > 0 {
		modLine = "`" + strings.Join(mods, "` • `") + "`"
	}
	if strings.TrimSpace(changes) == "" {
		changes = "- **Update:** Maintenance release"
	}
	return strings.TrimSpace(fmt.Sprintf(`## %s
_Released: %s_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `+"`%s`"+` ➡️ **`+"`%s`"+`**
- **Supported Architectures:** `+"`linux/amd64`"+` & `+"`linux/arm64`"+` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `+"`go %s`"+` *(static binary, build image `+"`%s`"+`)*
- **Ubuntu Runtime:** `+"`%s`"+`
- **Go Modules:** %s

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `+"`%s:%s`"+` (`+"`%s`"+`)
- **Latest Tag:** `+"`%s:latest`"+`

### 🚀 What's Changed
%s
`, bare, today, prev, version, goVer, goImage, ubuntuImage, modLine, image, version, digest, image, changes))
}

func findRelease(text, version string) (block string, start, end int, found bool) {
	bare := strings.TrimPrefix(version, "v")
	markers := []string{"## [" + version + "]", "## " + version + "\n", "## " + bare + "\n"}
	idx := -1
	for _, m := range markers {
		if i := strings.Index(text, m); i >= 0 && (idx < 0 || i < idx) {
			idx = i
		}
	}
	if idx < 0 {
		return "", 0, 0, false
	}
	rest := text[idx+1:]
	rel := len(text)
	for _, sep := range []string{"\n## [", "\n## v", "\n## "} {
		if p := strings.Index(rest, sep); p >= 0 {
			at := idx + 1 + p
			if at < rel {
				rel = at
			}
		}
	}
	if hr := strings.Index(rest, "\n---\n"); hr >= 0 {
		at := idx + 1 + hr
		if at < rel {
			rel = at
		}
	}
	return strings.TrimSpace(text[idx:rel]), idx, rel, true
}

func main() {
	version := flag.String("version", "", "New version, e.g. v1.1.0")
	extract := flag.String("extract", "", "Version to extract release notes for")
	image := flag.String("image", "ghcr.io/boystyle2010/ubuntu-update", "GHCR image name without a tag")
	digest := flag.String("digest", "", "Image digest, sha256:… (release notes only)")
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
		block, _, _, found := findRelease(string(data), *extract)
		if !found {
			fmt.Fprintf(os.Stderr, "No section %s found in CHANGELOG.md\n", *extract)
			os.Exit(1)
		}
		if *digest != "" {
			block = strings.ReplaceAll(block, "sha256:pending", *digest)
		}
		fmt.Println(block)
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
	prev := previousTag(*version)

	body, start, end, found := sectionBody(text, "Unreleased")
	body = strings.TrimSpace(body)

	if block, vStart, vEnd, exists := findRelease(text, *version); exists {
		changes := strings.Join(changeLines(block), "\n")
		extra := strings.Join(changeLines(body), "\n")
		if extra != "" {
			if changes != "" {
				changes += "\n"
			}
			changes += extra
		}
		if !strings.Contains(block, "Component & Version Matrix") && changes == "" {
			fmt.Fprintln(os.Stderr, "Section", *version, "has no notes to restyle")
			os.Exit(1)
		}
		updated := block
		if !strings.Contains(block, "Component & Version Matrix") {
			updated = releaseBlock(*version, prev, today, *image, *digest, changes)
		} else {
			updated = regexp.MustCompile(`_Released: [^_]+_`).ReplaceAllString(updated, "_Released: "+today+"_")
			if *digest != "" {
				updated = strings.ReplaceAll(updated, "sha256:pending", *digest)
			}
		}
		text = text[:vStart] + updated + "\n\n" + strings.TrimLeft(text[vEnd:], "\n")
		if found && strings.TrimSpace(body) != "" && !strings.Contains(body, "Component & Version Matrix") {
			text = strings.Replace(text, body, "", 1)
		}
		text = strings.ReplaceAll(text, "\n\n\n\n", "\n\n")
		if err := os.WriteFile(changelogPath, []byte(text), 0644); err != nil {
			fmt.Fprintln(os.Stderr, "cannot write CHANGELOG.md:", err)
			os.Exit(1)
		}
		fmt.Printf("Updated CHANGELOG: %s - %s\n", *version, today)
		return
	}

	changes := strings.Join(changeLines(body), "\n")
	if changes == "" {
		changes = strings.Join(changeLines(renderGroups(commitsSinceLastTag())), "\n")
	}
	if changes == "" {
		fmt.Fprintln(os.Stderr, "Nothing to release: [Unreleased] is empty and there are no feat:/fix:/security:/perf: commits since the last tag.")
		os.Exit(1)
	}

	block := releaseBlock(*version, prev, today, *image, *digest, changes)
	if found {
		text = text[:start] + "## [Unreleased]\n\n" + block + "\n\n" + strings.TrimLeft(text[end:], "\n")
	} else if m := versionHeaderRe.FindStringIndex(text); m != nil {
		text = text[:m[0]] + "## [Unreleased]\n\n" + block + "\n\n" + text[m[0]:]
	} else {
		text = strings.TrimRight(text, "\n") + "\n\n## [Unreleased]\n\n" + block + "\n"
	}
	text = strings.ReplaceAll(text, "\n\n\n\n", "\n\n")
	if err := os.WriteFile(changelogPath, []byte(text), 0644); err != nil {
		fmt.Fprintln(os.Stderr, "cannot write CHANGELOG.md:", err)
		os.Exit(1)
	}
	fmt.Printf("Updated CHANGELOG: %s - %s\n", *version, today)
}
