// Shuffle models whole-folder moves. It never opens files for writing.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"unicode/utf8"
)

const scratchID = "__scratch__"

type Drive struct {
	ID   string `json:"id"`
	Free int64  `json:"free"`
}

type Folder struct {
	ID     string `json:"id"`
	Size   int64  `json:"size"`
	From   string `json:"from"`
	To     string `json:"to"`
	Pinned bool   `json:"pinned,omitempty"`
}

type Layout struct {
	Drives  []Drive  `json:"drives"`
	Folders []Folder `json:"folders"`
}

type Move struct {
	Folder string `json:"folder"`
	Size   int64  `json:"size"`
	From   string `json:"from"`
	To     string `json:"to"`
}

type Result struct {
	Status  string `json:"status"`
	Total   int64  `json:"total"`
	Moves   []Move `json:"moves"`
	States  int    `json:"states"`
	Reason  string `json:"reason,omitempty"`
	Scratch *int64 `json:"scratch,omitempty"`
}

// Missing free space is distinct from an explicitly full drive.
func readLayout(r io.Reader) (Layout, error) {
	var raw struct {
		Drives []struct {
			ID   string `json:"id"`
			Free *int64 `json:"free"`
		} `json:"drives"`
		Folders []Folder `json:"folders"`
	}
	const maxInput = 1 << 20
	data, err := io.ReadAll(io.LimitReader(r, maxInput+1))
	if err != nil {
		return Layout{}, err
	}
	if len(data) > maxInput || !utf8.Valid(data) {
		return Layout{}, errors.New("expected UTF-8 JSON of at most 1 MiB")
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return Layout{}, err
	}
	if err := dec.Decode(new(interface{})); err != io.EOF {
		return Layout{}, errors.New("expected a single JSON object")
	}
	p := Layout{Folders: raw.Folders}
	for _, d := range raw.Drives {
		if d.Free == nil {
			return Layout{}, fmt.Errorf("drive %q requires free space", d.ID)
		}
		p.Drives = append(p.Drives, Drive{d.ID, *d.Free})
	}
	return p, nil
}

// Each byte of a state is the index of the drive holding that folder.
// Capacities refer only to the tracked folders and usable free space.
// Excluded data and headroom have already been subtracted by the caller.
type problem struct {
	Layout
	capacity []int64
	initial  string
	goal     string
	volume   int64
}

func compileLayout(p Layout) (*problem, error) {
	if len(p.Drives) < 1 || len(p.Drives) > 16 || p.Folders == nil || len(p.Folders) > 1024 {
		return nil, errors.New("expected 1–16 drives and a folders array with up to 1024 entries")
	}
	m := &problem{Layout: p}
	index := make(map[string]byte)
	for i, d := range p.Drives {
		_, duplicate := index[d.ID]
		if strings.TrimSpace(d.ID) == "" || duplicate || d.ID == scratchID || d.Free < 0 {
			return nil, fmt.Errorf("invalid, reserved or duplicate drive %q, or negative free space", d.ID)
		}
		index[d.ID] = byte(i)
		m.capacity = append(m.capacity, d.Free)
	}
	ids := make(map[string]bool)
	initial, goal := make([]byte, len(p.Folders)), make([]byte, len(p.Folders))
	for i, f := range p.Folders {
		from, okA := index[f.From]
		to, okB := index[f.To]
		if !okA || !okB || strings.TrimSpace(f.ID) == "" || ids[f.ID] || f.Size <= 0 {
			return nil, fmt.Errorf("invalid or duplicate folder %q, nonpositive size or unknown drive", f.ID)
		}
		if f.Pinned && from != to {
			return nil, fmt.Errorf("pinned folder %q must remain on its original drive", f.ID)
		}
		if f.Size > math.MaxInt64-m.volume || f.Size > math.MaxInt64-m.capacity[from] {
			return nil, errors.New("capacity or total size exceeds signed 64-bit range")
		}
		m.volume += f.Size
		m.capacity[from] += f.Size
		initial[i], goal[i] = from, to
		ids[f.ID] = true
	}
	m.initial, m.goal = string(initial), string(goal)
	return m, nil
}
