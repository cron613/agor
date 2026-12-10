package vm_test

import "testing"

func TestMemoFuncCachesRepeatedCalls(t *testing.T) {
	// log.push (a method call on the outer global, not an assignment to
	// it) is what lets this observe calls without hitting Agor's
	// function-local-scoping rule — see LANGUAGE.md's "Variables and
	// assignment" section.
	src := `
log = []
memo func slowsq(n):
    log.push(n)
    return n * n

print(slowsq(5))
print(slowsq(5))
print(slowsq(5))
print(slowsq(6))
print(len(log))
`
	expectOutput(t, src, "25\n25\n25\n36\n2\n")
}

func TestMemoFuncCorrectResults(t *testing.T) {
	src := `
memo func fib(n):
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)

print(fib(0), fib(1), fib(10), fib(30))
`
	expectOutput(t, src, "0 1 55 832040\n")
}

func TestMemoFuncHandlesNonHashableArgsWithoutCaching(t *testing.T) {
	// A list argument can't be a cache key; the call should still just run
	// normally rather than erroring or crashing.
	src := `
memo func total(xs):
    return len(xs)

print(total([1, 2, 3]))
print(total([1, 2]))
`
	expectOutput(t, src, "3\n2\n")
}

func TestMemoFuncDistinguishesArgTypes(t *testing.T) {
	// int 5, float 5.0, and string "5" must not collide in the cache.
	src := `
memo func describe(x):
    return str(type(x)) + ":" + str(x)

print(describe(5))
print(describe(5.0))
print(describe("5"))
`
	expectOutput(t, src, "int:5\nfloat:5.0\nstring:5\n")
}
