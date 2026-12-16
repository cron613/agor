package vm_test

import (
	"io"
	"strings"
	"testing"

	"agor/internal/builtins"
	"agor/internal/compiler"
	"agor/internal/parser"
	"agor/internal/vm"
)

const fibSrc = `
func fib(n):
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)

fib(27)
`

func BenchmarkFib(b *testing.B) {
	prog, err := parser.Parse(fibSrc)
	if err != nil {
		b.Fatal(err)
	}
	chunk, err := compiler.Compile(prog)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v := vm.New()
		if err := v.Run(chunk); err != nil {
			b.Fatal(err)
		}
	}
}

// callLoopSrc isolates plain (non-recursive, non-memo) call overhead: one
// million flat OpCall dispatches through doCall's *Function fast path, with
// no branching fan-out and no builtin dispatch to muddy the measurement.
const callLoopSrc = `
func inc(x):
    return x + 1

total = 0
i = 0
while i < 1000000:
    total = inc(total)
    i = i + 1
`

func BenchmarkCallLoop(b *testing.B) {
	prog, err := parser.Parse(callLoopSrc)
	if err != nil {
		b.Fatal(err)
	}
	chunk, err := compiler.Compile(prog)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v := vm.New()
		if err := v.Run(chunk); err != nil {
			b.Fatal(err)
		}
	}
}

// recursiveCountdownSrc isolates recursive call overhead from fib's
// exponential branching: each call makes exactly one further call, to a
// bounded depth (well under MaxCallDepth) repeated many times, for roughly
// the same total call volume as the other benchmarks here.
const recursiveCountdownSrc = `
func countdown(n):
    if n <= 0:
        return 0
    return countdown(n - 1)

total = 0
i = 0
while i < 10000:
    total = total + countdown(100)
    i = i + 1
`

func BenchmarkRecursiveCountdown(b *testing.B) {
	prog, err := parser.Parse(recursiveCountdownSrc)
	if err != nil {
		b.Fatal(err)
	}
	chunk, err := compiler.Compile(prog)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v := vm.New()
		if err := v.Run(chunk); err != nil {
			b.Fatal(err)
		}
	}
}

// builtinCallSrc isolates doCall's *Builtin path (callBuiltin): one million
// calls into the native len() builtin, which does no allocation and no I/O
// of its own, so the measurement reflects call dispatch, not builtin work.
const builtinCallSrc = `
xs = [1, 2, 3, 4, 5]
total = 0
i = 0
while i < 1000000:
    total = total + len(xs)
    i = i + 1
`

func BenchmarkBuiltinCall(b *testing.B) {
	prog, err := parser.Parse(builtinCallSrc)
	if err != nil {
		b.Fatal(err)
	}
	chunk, err := compiler.Compile(prog)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v := vm.New()
		builtins.Install(v, io.Discard, strings.NewReader(""))
		if err := v.Run(chunk); err != nil {
			b.Fatal(err)
		}
	}
}
