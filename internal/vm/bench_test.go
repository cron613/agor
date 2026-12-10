package vm_test

import (
	"testing"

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
