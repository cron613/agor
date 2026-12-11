package vm_test
import "testing"
func TestTypedVector(t *testing.T){expectOutput(t,"static v: vector[int] = [1, 2]\nv.push(3)\nv[0] = 4\nprint(v[0], len(v), type(v))\n","4 3 vector\n")}
