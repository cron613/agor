package vm_test
import "testing"
func TestDeferredTypes(t *testing.T){
 expectOutput(t,"u = uncertain(100,5)\nprint(u.minimum(),u.maximum(),u.contains(102))\nx = lazy(lambda: 100*200)\nprint(x.evaluated(),x.get(),x.evaluated(),x.get())\n","95 105 true\nfalse 20000 true 20000\n")
}
