package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestNotices_AreUpToDate fails after a changed dependency until somebody runs
// "go generate ./internal/about".
func TestNotices_AreUpToDate(t *testing.T) {
	list, texts, err := collect()
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][]byte{"components.json": list, "licences.txt": texts} {
		got, err := os.ReadFile(filepath.Join("..", "..", "internal", "about", name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want) {
			t.Errorf("%s is out of date: run go generate ./internal/about", name)
		}
	}
}
