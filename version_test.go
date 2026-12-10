package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestVersionMatchesFile(t *testing.T) {
	data, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("cannot read VERSION: %v", err)
	}
	want := strings.TrimSpace(string(data))
	if version != want {
		t.Fatalf("version.go = %q, VERSION = %q; keep them in sync", version, want)
	}
	if !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(version) {
		t.Fatalf("version %q must use the x.y.z format", version)
	}
}
