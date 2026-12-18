// Command check-base-images checks and updates the base images the app uses
// (golang, ubuntu) via the Docker Hub API.
//
// Used in: release.yml (before releasing) and check-base-images.yml (weekly).
//
// Rules:
//   - golang: keep the "-bookworm" suffix, only move to a newer patch within the
//     same 1.x line (e.g. 1.27-bookworm -> 1.27.5-bookworm). Never jump minor
//     (1.27 -> 1.28) or major versions — a minor/major jump can change build
//     behavior, so it must be done manually and tested separately. When a newer
//     minor exists the tool prints a NOTICE (and a GitHub Actions ::notice::);
//     edit "FROM golang:1.28-bookworm" in the Dockerfile by hand, then run this
//     tool again.
//   - ubuntu: stay on the current LTS line (e.g. 26.04), only move to a newer
//     26.04.x if one exists. A newer LTS (YY.04 with an even YY) is only
//     reported with a NOTICE, never applied automatically.
//   - go.mod: sync "go 1.x" with the golang image (minor part only, e.g. go 1.27).
//   - If anything changes: edit the Dockerfile (+ go.mod) and write to
//     CHANGELOG [Unreleased].
//
// Run manually: go run scripts/check-base-images.go --update
// Dry run:      go run scripts/check-base-images.go --dry-run
//go:build ignore

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// rootDir returns the repo root (the parent of the directory holding this file).
func rootDir() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "."
	}
	return filepath.Dir(filepath.Dir(file))
}

func hubTags(repo, nameFilter string, pageSize int) ([]string, error) {
	url := fmt.Sprintf("https://hub.docker.com/v2/repositories/library/%s/tags?page_size=%d&name=%s",
		repo, pageSize, nameFilter)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ubuntu-update-check")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var data struct {
		Results []struct {
			Name string `json:"name"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, err
	}
	tags := make([]string, 0, len(data.Results))
	for _, t := range data.Results {
		tags = append(tags, t.Name)
	}
	return tags, nil
}

var numRe = regexp.MustCompile(`\d+`)

// verNums extracts all numbers from a tag, e.g. "1.23.12-bookworm" -> [1 23 12].
func verNums(tag string) []int {
	parts := numRe.FindAllString(tag, -1)
	nums := make([]int, 0, len(parts))
	for _, p := range parts {
		n, _ := strconv.Atoi(p)
		nums = append(nums, n)
	}
	return nums
}

// compareVer compares two version number lists like Python tuple comparison:
// element by element; a shorter list that is a prefix of the longer one is smaller.
func compareVer(a, b []int) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(a) < len(b):
		return -1
	case len(a) > len(b):
		return 1
	default:
		return 0
	}
}

var golangCurRe = regexp.MustCompile(`^(\d+)\.(\d+)(?:\.\d+)?-bookworm$`)

// latestGolangBookworm returns the newest 1.23.x-bookworm patch for the current
// tag. It never jumps minor or major versions.
func latestGolangBookworm(current string) (string, error) {
	m := golangCurRe.FindStringSubmatch(current)
	if m == nil {
		return current, nil
	}
	major, minor := m[1], m[2]
	tags, err := hubTags("golang", major+"."+minor+".", 20)
	if err != nil {
		return "", err
	}
	candRe := regexp.MustCompile(`^` + regexp.QuoteMeta(major) + `\.` + regexp.QuoteMeta(minor) + `(?:\.\d+)?-bookworm$`)
	best := current
	for _, t := range tags {
		if !candRe.MatchString(t) {
			continue
		}
		if compareVer(verNums(t), verNums(best)) > 0 {
			best = t
		}
	}
	return best, nil
}

var ubuntuCurRe = regexp.MustCompile(`^(\d+\.04)(?:\.\d+)?$`)

// latestUbuntuLTS returns the newest tag of the current LTS line (e.g.
// 26.04.x), never jumping to the next release. "26.04" counts as 26.04.0.
func latestUbuntuLTS(current string) (string, error) {
	m := ubuntuCurRe.FindStringSubmatch(current)
	if m == nil {
		return current, nil
	}
	series := m[1]
	tags, err := hubTags("ubuntu", series, 20)
	if err != nil {
		return "", err
	}
	candRe := regexp.MustCompile(`^` + regexp.QuoteMeta(series) + `(?:\.\d+)?$`)
	norm := func(t string) []int {
		if t == series {
			t += ".0"
		}
		return verNums(t)
	}
	best := current
	for _, t := range tags {
		if !candRe.MatchString(t) {
			continue
		}
		if compareVer(norm(t), norm(best)) > 0 {
			best = t
		}
	}
	return best, nil
}

// newerGolangMinor returns the newest "1.N" line above the current one that has
// a -bookworm image ("" when none). It is only reported, never applied.
func newerGolangMinor(current string) string {
	m := golangCurRe.FindStringSubmatch(current)
	if m == nil {
		return ""
	}
	cur := verNums(m[1] + "." + m[2])
	tags, err := hubTags("golang", "-bookworm", 100)
	if err != nil {
		return ""
	}
	re := regexp.MustCompile(`^(\d+\.\d+)\.\d+-bookworm$`)
	best := ""
	for _, t := range tags {
		mm := re.FindStringSubmatch(t)
		if mm == nil {
			continue
		}
		v := verNums(mm[1])
		if compareVer(v, cur) > 0 && (best == "" || compareVer(v, verNums(best)) > 0) {
			best = mm[1]
		}
	}
	return best
}

// newerUbuntuLTS returns the newest LTS series (YY.04, even YY) above the
// current one ("" when none). It is only reported, never applied.
func newerUbuntuLTS(current string) string {
	m := ubuntuCurRe.FindStringSubmatch(current)
	if m == nil {
		return ""
	}
	cur := verNums(m[1])
	tags, err := hubTags("ubuntu", ".04", 100)
	if err != nil {
		return ""
	}
	re := regexp.MustCompile(`^(\d+)\.04$`)
	best := ""
	for _, t := range tags {
		mm := re.FindStringSubmatch(t)
		if mm == nil {
			continue
		}
		yy := verNums(mm[1])
		if len(yy) == 0 || yy[0]%2 != 0 {
			continue // only LTS releases
		}
		if compareVer(verNums(t), cur) > 0 && (best == "" || compareVer(verNums(t), verNums(best)) > 0) {
			best = t
		}
	}
	return best
}

func notice(msg string) {
	fmt.Println("NOTICE:", msg)
	if os.Getenv("GITHUB_ACTIONS") == "true" {
		fmt.Println("::notice title=Base image::" + msg)
	}
}

func addChangelogLine(changelogPath, entry string) error {
	data, err := os.ReadFile(changelogPath)
	text := ""
	if err == nil {
		text = string(data)
	} else {
		text = "# Changelog\n\n## [Unreleased]\n"
	}
	if strings.Contains(text, entry) {
		return nil
	}
	if !strings.Contains(text, "## [Unreleased]") {
		text = "# Changelog\n\n## [Unreleased]\n\n" + text
	}
	lines := strings.SplitAfter(text, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "## [Unreleased]") {
			continue
		}
		insertAt := i + 1
		for j := i + 1; j < len(lines); j++ {
			if strings.HasPrefix(lines[j], "### Base images") {
				insertAt = j + 1
				break
			}
			if strings.HasPrefix(lines[j], "## [") {
				break
			}
		}
		if insertAt == i+1 {
			// Insert a "### Base images" section right after [Unreleased].
			rest := append([]string{"\n", "### Base images\n", "\n"}, lines[insertAt:]...)
			lines = append(lines[:insertAt], rest...)
			insertAt += 3
		}
		rest := append([]string{"- " + entry + "\n"}, lines[insertAt:]...)
		lines = append(lines[:insertAt], rest...)
		break
	}
	return os.WriteFile(changelogPath, []byte(strings.Join(lines, "")), 0644)
}

func main() {
	update := flag.Bool("update", false, "Write changes to Dockerfile/go.mod/CHANGELOG")
	dryRun := flag.Bool("dry-run", false, "Print only, do not write files")
	flag.Parse()
	doWrite := *update && !*dryRun

	root := rootDir()
	dockerfilePath := filepath.Join(root, "Dockerfile")
	gomodPath := filepath.Join(root, "go.mod")
	changelogPath := filepath.Join(root, "CHANGELOG.md")

	dockerfileBytes, err := os.ReadFile(dockerfilePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot read Dockerfile:", err)
		os.Exit(1)
	}
	dockerfile := string(dockerfileBytes)

	goRe := regexp.MustCompile(`FROM golang:([^\s]+) AS build`)
	ubRe := regexp.MustCompile(`FROM ubuntu:([^\s]+)`)
	mGo := goRe.FindStringSubmatch(dockerfile)
	mUb := ubRe.FindStringSubmatch(dockerfile)
	if mGo == nil || mUb == nil {
		fmt.Fprintln(os.Stderr, "FROM golang / FROM ubuntu not found in Dockerfile")
		os.Exit(1)
	}
	curGo, curUb := mGo[1], mUb[1]
	fmt.Printf("Current: golang:%s, ubuntu:%s\n", curGo, curUb)

	newGo, err := latestGolangBookworm(curGo)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: could not reach the Docker Hub API (%v) — keeping the current bases.\n", err)
		return
	}
	newUb, err := latestUbuntuLTS(curUb)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: could not reach the Docker Hub API (%v) — keeping the current bases.\n", err)
		return
	}
	fmt.Printf("Latest: golang:%s, ubuntu:%s\n", newGo, newUb)
	if v := newerGolangMinor(curGo); v != "" {
		notice(fmt.Sprintf("Go %s is available (Dockerfile uses golang:%s). Move to a new minor by hand: FROM golang:%s-bookworm + go.mod, then build and test.", v, curGo, v))
	}
	if v := newerUbuntuLTS(curUb); v != "" {
		notice(fmt.Sprintf("Ubuntu %s LTS is available (Dockerfile uses ubuntu:%s). Move to it by hand, then build and test.", v, curUb))
	}

	var changes []string
	if newGo != curGo {
		changes = append(changes, fmt.Sprintf("Update golang base image %s -> %s", curGo, newGo))
		dockerfile = strings.Replace(dockerfile, "FROM golang:"+curGo+" AS build", "FROM golang:"+newGo+" AS build", 1)
		// Sync go.mod: go 1.<minor> per the golang image.
		if gm := regexp.MustCompile(`^(\d+)\.(\d+)`).FindStringSubmatch(newGo); gm != nil {
			if gomodBytes, err := os.ReadFile(gomodPath); err == nil {
				gomod := string(gomodBytes)
				newGomod := regexp.MustCompile(`(?m)^go \d+\.\d+$`).ReplaceAllString(gomod, "go "+gm[1]+"."+gm[2])
				if newGomod != gomod {
					changes = append(changes, fmt.Sprintf("Update go.mod: go %s.%s", gm[1], gm[2]))
					if doWrite {
						if err := os.WriteFile(gomodPath, []byte(newGomod), 0644); err != nil {
							fmt.Fprintln(os.Stderr, "cannot write go.mod:", err)
							os.Exit(1)
						}
					}
				}
			}
		}
	}
	if newUb != curUb {
		changes = append(changes, fmt.Sprintf("Update ubuntu base image %s -> %s", curUb, newUb))
		dockerfile = strings.Replace(dockerfile, "FROM ubuntu:"+curUb, "FROM ubuntu:"+newUb, 1)
	}

	if len(changes) == 0 {
		fmt.Println("Base images are already up to date, no update needed.")
		return
	}
	for _, c := range changes {
		fmt.Println(" -", c)
	}
	if doWrite {
		if err := os.WriteFile(dockerfilePath, []byte(dockerfile), 0644); err != nil {
			fmt.Fprintln(os.Stderr, "cannot write Dockerfile:", err)
			os.Exit(1)
		}
		for _, c := range changes {
			if err := addChangelogLine(changelogPath, c); err != nil {
				fmt.Fprintln(os.Stderr, "cannot update CHANGELOG:", err)
				os.Exit(1)
			}
		}
		fmt.Println("Wrote Dockerfile (+ go.mod) and CHANGELOG [Unreleased].")
	} else {
		fmt.Println("(dry-run: no files written, run with --update to write.)")
	}
}
