//go:build js && wasm

// Command planner exposes the offline manifest parser to a browser.
package main

import (
	"encoding/json"
	"syscall/js"

	"github.com/chenjiexu/cratehop/internal/parser"
)

func main() {
	js.Global().Set("cratehopPlan", js.FuncOf(plan))
	select {}
}

func plan(_ js.Value, args []js.Value) any {
	if len(args) != 1 || args[0].Type() != js.TypeString {
		return `{"error":"expected one text argument"}`
	}
	batch, err := parser.ParseManifest(args[0].String())
	if err != nil {
		data, _ := json.Marshal(map[string]string{"error": err.Error()})
		return string(data)
	}
	data, err := json.Marshal(batch.Plan())
	if err != nil {
		return `{"error":"cannot encode the plan"}`
	}
	return string(data)
}
