package vm_test
import "testing"
func TestPackedStorage(t *testing.T){
 expectOutput(t,"b = buffer(8)\nb[0] = 255\nprint(b[0],len(b))\nt = tensor([2,3],\"i32\")\nt.set([1,2],42)\nprint(t.get([1,2]),len(t))\n","255 8\n42 6\n")
}
