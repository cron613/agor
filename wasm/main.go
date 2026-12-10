// Command wasm builds the browser Agor Playground: the same lexer, parser,
// compiler, and VM used by the CLI, compiled to WebAssembly and exposed to
// JavaScript as a single __agor_run(source) function. This exists so a
// complete beginner can try Agor at a web page with nothing installed —
// see web/ for the TypeScript front end that calls into this.
//
//go:build js && wasm

package main

import (
	"bytes"
	"strings"
	"syscall/js"

	"agor/internal/builtins"
	"agor/internal/compiler"
	"agor/internal/parser"
	"agor/internal/vm"
)

// maxSteps caps a single run so a beginner's accidental infinite loop
// freezes the Agor program, not the browser tab.
const maxSteps = 50_000_000

func runAgor(this js.Value, args []js.Value) any {
	if len(args) < 1 {
		return "error: no source given"
	}
	src := args[0].String()

	var out bytes.Buffer
	v := vm.New()
	builtins.Install(v, &out, strings.NewReader(""))
	// input() has no real stdin in a browser tab; bridge it to a native
	// prompt() dialog so interactive programs (like the guessing game)
	// still work.
	v.RegisterBuiltin("input", &vm.Builtin{Name: "input", Fn: func(fnArgs []any) (any, error) {
		promptText := ""
		if len(fnArgs) > 0 {
			promptText = vm.ToDisplayString(fnArgs[0])
		}
		result := js.Global().Call("prompt", promptText)
		if result.IsNull() || result.IsUndefined() {
			return "", nil
		}
		return result.String(), nil
	}})
	v.MaxSteps = maxSteps

	prog, err := parser.Parse(src)
	if err != nil {
		out.WriteString("구문 오류: " + err.Error() + "\n")
		return out.String()
	}
	chunk, err := compiler.Compile(prog)
	if err != nil {
		out.WriteString("컴파일 오류: " + err.Error() + "\n")
		return out.String()
	}
	if err := v.Run(chunk); err != nil {
		out.WriteString("실행 오류: " + err.Error() + "\n")
	}
	return out.String()
}

func main() {
	js.Global().Set("__agor_run", js.FuncOf(runAgor))
	select {} // keep the Go/WASM runtime alive so JS can keep calling in
}
