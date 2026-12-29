//go:build js && wasm

package main

import (
	"encoding/json"
	"strings"
	"syscall/js"
)

func callSolve(_ js.Value, args []js.Value) any {
	if len(args) != 2 || args[0].Type() != js.TypeString || args[1].Type() != js.TypeString {
		return `{"error":"Expected layout JSON and mode strings."}`
	}
	result, err := solve(strings.NewReader(args[0].String()), args[1].String())
	if err != nil {
		msg, _ := json.Marshal(map[string]string{"error": err.Error()})
		return string(msg)
	}
	data, _ := json.Marshal(result)
	return string(data)
}

func main() {
	js.Global().Set("shuffleSolve", js.FuncOf(callSolve))
	select {}
}
