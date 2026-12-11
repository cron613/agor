package vm_test
import "testing"
func TestTypeTransition(t *testing.T){
 expectOutput(t,"static x: int = 10\ndynamic x\nx = \"hello\"\nstatic x: string\nprint(x)\nstatic x: int = 42\nprint(x)\n","hello\n42\n")
}
func TestLocalTypeTransition(t *testing.T){
 expectOutput(t,"func f():\n    static x: int = 10\n    dynamic x\n    x = \"local\"\n    static x: string\n    return x\nprint(f())\n","local\n")
}
