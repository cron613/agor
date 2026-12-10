package checker_test

import (
	"strings"
	"testing"

	"agor/internal/checker"
	"agor/internal/parser"
)

func check(t *testing.T, src string) []*checker.Issue {
	t.Helper()
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	return checker.Check(prog)
}

func wantOne(t *testing.T, issues []*checker.Issue, sev checker.Severity, substr string) {
	t.Helper()
	for _, iss := range issues {
		if iss.Severity == sev && strings.Contains(iss.Msg, substr) {
			return
		}
	}
	t.Fatalf("expected an issue containing %q, got: %v", substr, issues)
}

func wantNone(t *testing.T, issues []*checker.Issue) {
	t.Helper()
	if len(issues) != 0 {
		t.Fatalf("expected no issues, got: %v", issues)
	}
}

func TestCleanProgram(t *testing.T) {
	wantNone(t, check(t, `
func fib(n):
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)

for i in range(10):
    print(fib(i))
`))
}

func TestNewRuntimeBuiltinsAreRecognizedAndChecked(t *testing.T) {
	wantNone(t, check(t, `
values = [1, 2, 3]
print(sum(values), min(values), max(values))
`))
	wantOne(t, check(t, `sum()`), checker.SeverityError, "sum() takes 1 argument")
	wantOne(t, check(t, `wait_all([], [])`), checker.SeverityError, "wait_all() takes 1 argument")
}

func TestUndefinedGlobal(t *testing.T) {
	wantOne(t, check(t, `print(mystery)`), checker.SeverityError, "undefined name 'mystery'")
}

func TestUndefinedInsideFunction(t *testing.T) {
	wantOne(t, check(t, `
func f():
    return mystery
`), checker.SeverityError, "undefined name 'mystery'")
}

func TestForwardReferenceIsFine(t *testing.T) {
	// Calling a function declared later in the file is legal in Agor.
	wantNone(t, check(t, `
func a():
    return b()

func b():
    return 1

print(a())
`))
}

func TestLocalAssignedLaterInFunctionIsFine(t *testing.T) {
	wantNone(t, check(t, `
func f():
    x = 1
    return x
`))
}

func TestGlobalAssignedLaterAtTopLevel(t *testing.T) {
	// Order-independent by design: this is accepted even though a stricter
	// checker could flag it as "used before assignment".
	wantNone(t, check(t, `
func f():
    return g

g = 1
print(f())
`))
}

func TestArityMismatchUserFunction(t *testing.T) {
	wantOne(t, check(t, `
func add(a, b):
    return a + b

add(1)
`), checker.SeverityError, "add() takes 2 argument(s) but 1 were given")
}

func TestArityMismatchBuiltin(t *testing.T) {
	wantOne(t, check(t, `len(1, 2)`), checker.SeverityError, "len() takes 1 argument(s) but 2 were given")
}

func TestArityRangeAcceptsVariants(t *testing.T) {
	wantNone(t, check(t, `
range(10)
range(0, 10)
range(0, 10, 2)
`))
}

func TestArityNotCheckedWhenReassigned(t *testing.T) {
	wantNone(t, check(t, `
func add(a, b):
    return a + b

add = 5
print(add)
`))
}

func TestArityNotCheckedWhenBuiltinShadowed(t *testing.T) {
	wantNone(t, check(t, `
len = 5
print(len)
`))
}

func TestBreakOutsideLoop(t *testing.T) {
	wantOne(t, check(t, `break`), checker.SeverityError, "'break' outside loop")
}

func TestContinueOutsideLoop(t *testing.T) {
	wantOne(t, check(t, `continue`), checker.SeverityError, "'continue' outside loop")
}

func TestBreakInsideFunctionInsideLoopBodyIsFine(t *testing.T) {
	wantNone(t, check(t, `
for i in range(3):
    if i == 1:
        break
`))
}

func TestDuplicateParams(t *testing.T) {
	wantOne(t, check(t, `
func f(a, a):
    return a
`), checker.SeverityError, "duplicate parameter name")
}

func TestNestedFunctionRejected(t *testing.T) {
	wantOne(t, check(t, `
func outer():
    func inner():
        return 1
    return inner()
`), checker.SeverityError, "nested function definitions are not supported")
}

func TestUnreachableCodeAfterReturn(t *testing.T) {
	wantOne(t, check(t, `
func f():
    return 1
    print("dead")
`), checker.SeverityWarning, "unreachable code")
}

func TestUnreachableCodeAfterBreak(t *testing.T) {
	wantOne(t, check(t, `
for i in range(3):
    break
    print(i)
`), checker.SeverityWarning, "unreachable code")
}

func TestSpawnCleanCallIsFine(t *testing.T) {
	wantNone(t, check(t, `
func add(a, b):
    return a + b

t = spawn add(1, 2)
print(t.wait())
`))
}

func TestSpawnStillChecksTheWrappedCall(t *testing.T) {
	wantOne(t, check(t, `
func add(a, b):
    return a + b

t = spawn add(1)
`), checker.SeverityError, "add() takes 2 argument(s) but 1 were given")
}

func TestSpawnStillChecksUndefinedNames(t *testing.T) {
	wantOne(t, check(t, `t = spawn mystery()`), checker.SeverityError, "undefined name 'mystery'")
}

func TestRedefinedFunction(t *testing.T) {
	wantOne(t, check(t, `
func f():
    return 1

func f():
    return 2
`), checker.SeverityWarning, "is redefined")
}
