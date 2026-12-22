//go:build ignore

package main

import (
	"strings"
	"testing"
)

func TestSectionBodyStopsAtNextHeading(t *testing.T) {
	text := "# Changelog\n\n## [Unreleased]\n\n### Changed\n- only this\n\n## 0.8.15\n\n### What's Changed\n- old one\n\n## [v0.8.4]\n\n- ancient\n"
	body, _, _, found := sectionBody(text, "Unreleased")
	if !found {
		t.Fatal("missing section")
	}
	if strings.Contains(body, "old one") || strings.Contains(body, "ancient") {
		t.Fatalf("swallowed later releases: %q", body)
	}
	if !strings.Contains(body, "only this") {
		t.Fatalf("lost the new note: %q", body)
	}
	lines := changeLines(body)
	if len(lines) != 1 || !strings.Contains(lines[0], "only this") {
		t.Fatalf("lines: %v", lines)
	}
}
