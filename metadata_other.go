//go:build !js && !linux && !darwin

package main

import "io/fs"

const canInspectAllocation = false

// Generic Go filesystems do not expose a portable physical volume ID,
// link count or allocated block count. Only logical sizes are portable.
func metadata(root, info fs.FileInfo) (crossVolume, linked, sparse bool) {
	return false, false, false
}
