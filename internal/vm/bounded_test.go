package vm_test
import "testing"
func TestBoundedFunction(t *testing.T){
 expectOutput(t,"func work():\n    while true:\n        x = 1\nprint(bounded(work, 20, 42))\nprint(bounded(lambda: 7, 20, 0))\nprint(9)\n","42\n7\n9\n")
}
