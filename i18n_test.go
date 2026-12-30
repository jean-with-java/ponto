package main

import (
	"os"
	"regexp"
	"testing"
)

// Every key used in the code must exist in the locale file, and vice versa.
func TestLocaleKeys(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, m := range regexp.MustCompile(`\btr\("([^"]+)"`).FindAllSubmatch(src, -1) {
		key := string(m[1])
		used[key] = true
		if _, ok := messages[key]; !ok {
			t.Errorf("key %q is missing from the locale file", key)
		}
	}
	for key := range messages {
		if !used[key] {
			t.Errorf("key %q is not used in the code", key)
		}
	}
}

func TestTr(t *testing.T) {
	if got, want := tr("notice.lunch_end", "12:40", "30min"), "Almoço se encerra às 12:40 (30min)"; got != want {
		t.Errorf("tr = %q; want %q", got, want)
	}
	if got := tr("missing.key", 1); got != "missing.key" {
		t.Errorf("tr with unknown key = %q", got)
	}
}
