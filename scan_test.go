//go:build !js

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func testDir(t *testing.T) string {
	t.Helper()
	// Some systems place temporary files under a symlink, e.g. /var on macOS.
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestLocalInventory(t *testing.T) {
	root := testDir(t)
	sub := filepath.Join(root, "secret folder")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(sub, "secret file")
	if err := os.WriteFile(file, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	if err := run([]string{"scan", root}, nil, &output); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), "secret") || strings.Contains(output.String(), root) {
		t.Fatal("unexpected source path")
	}
	var report Inventory
	if err := json.Unmarshal([]byte(output.String()), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Entries) != 1 || report.Entries[0] != (ScanEntry{"item-001", 3, 1}) {
		t.Fatalf("%+v", report)
	}
	named, err := scan(root, true)
	if err != nil || named.Entries[0].Name != "secret folder" {
		t.Fatalf("%v %+v", err, named)
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "abc" {
		t.Fatal("fixture changed")
	}
	if _, err := scan(file, false); err == nil {
		t.Fatal("accepted file as root")
	}
}

func TestLinks(t *testing.T) {
	root := testDir(t)
	external := testDir(t)
	if err := os.WriteFile(filepath.Join(external, "unrelated"), []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "out")
	if err := os.Symlink(external, link); err != nil {
		t.Skip(err)
	}
	if _, err := scan(link, false); err == nil {
		t.Fatal("followed symbolic root")
	}
	result, err := scan(root, false)
	if err != nil || result.Skipped != 1 || len(result.Entries) > 0 {
		t.Fatalf("unexpected scan: %+v %v", result, err)
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return
	}
	file := filepath.Join(root, "data")
	if err := os.WriteFile(file, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(file, filepath.Join(root, "copy")); err != nil {
		t.Skip(err)
	}
	report, err := scan(root, false)
	if err != nil || report.HardLinks != 2 {
		t.Fatalf("hard links not flagged: %+v %v", report, err)
	}
}
