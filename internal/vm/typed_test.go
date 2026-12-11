package vm_test
import "testing"
func TestTypedVariables(t *testing.T) {
 expectOutput(t, "static x: int = 1\nx = 2\ndynamic y = 3\ny = \"ok\"\nprint(x,y)\n","2 ok\n")
}
