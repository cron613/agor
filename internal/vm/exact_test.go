package vm_test
import "testing"
func TestExactNumbers(t *testing.T){
 expectOutput(t,"print(fixed(\"10.25\",2)+fixed(\"20.75\",2))\nprint(rational(1,3)+rational(2,3))\n","31.00\n1\n")
}
