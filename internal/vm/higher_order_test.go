package vm_test
import "testing"
func TestHigherOrderFunctions(t *testing.T){
 expectOutput(t,"func add(a,b):\n    return a+b\nf = partial(add,10)\ng = compose(lambda x: x*2,f)\nprint(f(5),g(5))\n","15 30\n")
}
