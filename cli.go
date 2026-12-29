//go:build !js

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

const usage = `Shuffle · local storage planner
  shuffle plan PATH           Minimize the amount copied
  shuffle scratch PATH        Minimize temporary space, then the amount copied
  shuffle scan [--names] DIR  Count logical bytes by immediate child
For planning, use - to read JSON from stdin. All commands are read-only.
Scan reports anonymous item IDs unless you request names. Check free space,
backups and volume boundaries separately before acting on any simulation.`

func run(args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h" || args[0] == "help") {
		_, err := fmt.Fprintln(stdout, usage)
		return err
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if len(args) == 2 && (args[0] == "plan" || args[0] == "scratch") {
		if args[1] != "-" {
			f, err := os.Open(args[1])
			if err != nil {
				return err
			}
			defer f.Close()
			stdin = f
		}
		result, err := solve(stdin, args[0])
		if err != nil {
			return err
		}
		return enc.Encode(result)
	}
	if (len(args) == 2 || len(args) == 3 && args[1] == "--names") && args[0] == "scan" && args[len(args)-1] != "--names" {
		info, err := scan(args[len(args)-1], len(args) == 3)
		if err != nil {
			return err
		}
		return enc.Encode(info)
	}
	return errors.New(usage)
}

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
