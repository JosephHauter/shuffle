//go:build linux || darwin

package main

import (
	"io/fs"
	"syscall"
)

const canInspectAllocation = true

func metadata(root, info fs.FileInfo) (crossVolume, linked, sparse bool) {
	parent := root.Sys().(*syscall.Stat_t)
	st := info.Sys().(*syscall.Stat_t)
	// A sparse file, a compressed file and an inline file can all
	// occupy fewer blocks than their apparent length.
	return st.Dev != parent.Dev, st.Nlink > 1, st.Size > 0 && st.Blocks <= (st.Size-1)/512
}
