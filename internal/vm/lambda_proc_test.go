package vm_test

import (
	"testing"
)

func TestLambdaValuesAndLexicalCapture(t *testing.T) {
	src := `double = lambda x: x * 2
print(type(double), double(6))

func make_adder(offset):
    return lambda value: value + offset

add_ten = make_adder(10)
print(add_ten(5))
print(add_ten(-2))

func apply(operation, value):
    return operation(value)

print(apply(lambda n: n * n, 7))
`
	expectOutput(t, src, "lambda 12\n15\n8\n49\n")
}

func TestLambdaCapturesValueAtCreation(t *testing.T) {
	src := `func make_reader():
    value = 10
    reader = lambda: value
    value = 20
    return reader

read = make_reader()
print(read())
`
	expectOutput(t, src, "10\n")
}

func TestProcImplicitAndExplicitReturn(t *testing.T) {
	src := `proc area(width, height):
    result = width * height
    result

proc explicit(value):
    if value > 0:
        return value
    -value

print(type(area), area(5, 4))
print(explicit(7), explicit(-3))
`
	expectOutput(t, src, "proc 20\n7 3\n")
}

func TestLambdaCanBeSpawned(t *testing.T) {
	src := `func make_task(value):
    return lambda: value * 3

operation = make_task(14)
task = spawn operation()
print(task.wait())
`
	expectOutput(t, src, "42\n")
}

func TestNestedLambdaCapturesOuterParametersAndLocals(t *testing.T) {
	src := `func build(base):
    return lambda left: lambda right: base + left + right

combine = build(100)(20)
print(combine(3))
`
	expectOutput(t, src, "123\\n")
}
