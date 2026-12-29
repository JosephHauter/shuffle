//go:build !js

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
)

type ScanEntry struct {
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Files int64  `json:"files"`
}
type Inventory struct {
	Entries   []ScanEntry `json:"entries"`
	Skipped   int64       `json:"skipped"`
	Warning   string      `json:"warning"`
	HardLinks int64       `json:"hardLinkPaths"`
	Sparse    int64       `json:"possiblySparsePaths"`
}

const caution = "Logical bytes only. Counts each regular path separately. Skips symbolic links and special files. Check hard links, sparse files, shared volumes, compression and snapshots before estimating physical space. Reserve filesystem overhead separately."

// Check every component, including the root supplied to WalkDir. Intended
// for a stable local tree, not a tree concurrently modified by other users.
func rootInfo(path string) (fs.FileInfo, error) {
	var root fs.FileInfo
	for {
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 {
			return nil, errors.New("scan requires an accessible directory with no symbolic links in its path")
		}
		if root == nil {
			root = info
		}
		parent := filepath.Dir(path)
		if path == parent {
			return root, nil
		}
		path = parent
	}
}

// Only the requested directory's children appear in the inventory. An
// unreadable entry invalidates the scan. Never return a partial estimate.
func scan(path string, names bool) (Inventory, error) {
	if path == "" {
		return Inventory{}, errors.New("missing scan directory")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return Inventory{}, errors.New("invalid scan directory")
	}
	root, err := rootInfo(abs)
	if err != nil {
		return Inventory{}, err
	}
	out := Inventory{Entries: []ScanEntry{}, Warning: caution}
	children, err := os.ReadDir(abs)
	if err != nil {
		return Inventory{}, errors.New("unable to enumerate scan directory")
	}
	for _, child := range children {
		name := fmt.Sprintf("item-%03d", len(out.Entries)+1)
		if names {
			name = child.Name()
		}
		item := ScanEntry{Name: name}
		base := filepath.Join(abs, child.Name())
		include := false
		err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() && !info.IsDir() {
				out.Skipped++
				return nil
			}
			cross, linked, sparse := metadata(root, info)
			if cross {
				out.Skipped++
				if info.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			include = true
			if info.IsDir() {
				return nil
			}
			if info.Size() < 0 || item.Size > math.MaxInt64-info.Size() {
				return errors.New("size overflow")
			}
			item.Files++
			item.Size += info.Size()
			if linked {
				out.HardLinks++
			}
			if sparse {
				out.Sparse++
			}
			return nil
		})
		if err != nil {
			return Inventory{}, fmt.Errorf("cannot measure %q completely (unreadable, changed or too large). No partial inventory produced", item.Name)
		}
		if include {
			out.Entries = append(out.Entries, item)
		}
	}
	if !canInspectAllocation {
		out.Warning += " Link counts, allocated blocks and nested volume boundaries were not checked on this platform."
	}
	if out.Skipped > 0 {
		out.Warning += " Inventory is incomplete. Some paths were links, special files or nested volumes."
	}
	return out, nil
}
