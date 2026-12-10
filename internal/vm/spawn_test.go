package vm_test

import (
	"bytes"
	"strings"
	"testing"

	"agor/internal/builtins"
	"agor/internal/compiler"
	"agor/internal/parser"
	"agor/internal/vm"
)

func TestSpawnWaitReturnsResult(t *testing.T) {
	src := `
func fib(n):
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)

t = spawn fib(15)
print(t.wait())
`
	expectOutput(t, src, "610\n")
}

func TestSpawnRunsConcurrently(t *testing.T) {
	// Each worker records its arrival in a shared list, then spins until
	// every worker has arrived — this only finishes if the tasks are
	// genuinely running at the same time rather than one-at-a-time. (It
	// mutates `log` via .push() rather than assigning to it, since
	// assigning a same-named global from inside a function isn't possible
	// in Agor — that assignment would make the name local instead, per
	// the function-local-scoping rule documented in LANGUAGE.md.)
	src := `
func fib(n):
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)

log = []

func worker(n):
    log.push(n)
    spins = 0
    while len(log) < 4:
        spins = spins + 1
    return fib(n)

a = spawn worker(20)
b = spawn worker(21)
c = spawn worker(22)
d = spawn worker(23)
print(a.wait(), b.wait(), c.wait(), d.wait())
`
	expectOutput(t, src, "6765 10946 17711 28657\n")
}

func TestSpawnMultipleTasksCollectedThroughSharedList(t *testing.T) {
	src := `
func square(n):
    return n * n

tasks = []
n = 0
while n < 50:
    tasks.push(spawn square(n))
    n = n + 1

total = 0
for t in tasks:
    total = total + t.wait()
print(total)
`
	// sum of i*i for i in [0, 50)
	expectOutput(t, src, "40425\n")
}

func TestWaitAllKeepsTaskOrderAndNativeAggregates(t *testing.T) {
	src := `
func square(n):
    return n * n

tasks = [spawn square(4), spawn square(2), spawn square(3)]
results = wait_all(tasks)
print(results)
print(sum(results), min(results), max(results))
`
	expectOutput(t, src, "[16, 4, 9]\n29 4 16\n")
}

func TestTaskDoneDoesNotBlock(t *testing.T) {
	src := `
func value():
    return 42

t = spawn value()
while not t.done():
    x = 1
print(t.wait())
`
	expectOutput(t, src, "42\n")
}

func TestSpawnErrorSurfacesAtWait(t *testing.T) {
	src := `
func boom():
    return 1 / 0

t = spawn boom()
print("before wait")
t.wait()
`
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	chunk, err := compiler.Compile(prog)
	if err != nil {
		t.Fatalf("compile error: %v", err)
	}
	var out bytes.Buffer
	v := vm.New()
	builtins.Install(v, &out, strings.NewReader(""))
	err = v.Run(chunk)
	if err == nil {
		t.Fatal("expected the spawned task's error to surface at wait()")
	}
	if !strings.Contains(err.Error(), "division by zero") {
		t.Fatalf("expected division-by-zero error, got: %v", err)
	}
	if out.String() != "before wait\n" {
		t.Fatalf("expected spawn to not block the caller, got output: %q", out.String())
	}
}

func TestSpawnNonCallIsAParseError(t *testing.T) {
	if _, err := parser.Parse("t = spawn (1 + 2)\n"); err == nil {
		t.Fatal("expected a parse error: spawn must be followed by a call expression")
	}
}

func TestSpawnNonFunctionIsRejectedAtRuntime(t *testing.T) {
	// x() is a syntactically valid call — since Agor is dynamically typed,
	// only running it (here, trying to spawn it) reveals x isn't callable.
	// Unlike an arity mismatch, this is checked synchronously by doSpawn,
	// so it fails right at the spawn site rather than at wait().
	src := "x = 5\nt = spawn x()\n"
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	chunk, err := compiler.Compile(prog)
	if err != nil {
		t.Fatalf("compile error: %v", err)
	}
	v := vm.New()
	builtins.Install(v, &bytes.Buffer{}, strings.NewReader(""))
	err = v.Run(chunk)
	if err == nil {
		t.Fatal("expected a runtime error spawning a non-function")
	}
	if !strings.Contains(err.Error(), "not spawnable") {
		t.Fatalf("expected a 'not spawnable' error, got: %v", err)
	}
}

func TestSpawnWrongArityIsReportedAtWait(t *testing.T) {
	src := `
func add(a, b):
    return a + b

t = spawn add(1)
t.wait()
`
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	chunk, err := compiler.Compile(prog)
	if err != nil {
		t.Fatalf("compile error: %v", err)
	}
	v := vm.New()
	builtins.Install(v, &bytes.Buffer{}, strings.NewReader(""))
	err = v.Run(chunk)
	if err == nil {
		t.Fatal("expected an arity error")
	}
	if !strings.Contains(err.Error(), "takes 2 argument") {
		t.Fatalf("expected arity error, got: %v", err)
	}
}
