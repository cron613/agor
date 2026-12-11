package vm_test
import "testing"
func TestBitset(t *testing.T){expectOutput(t,"b = bits.bitset(130)\nb.set(129)\nb.set(64)\nb.toggle(64)\nprint(b.count(), b.test(129), len(b), type(b))\nb.reset()\nprint(b.count())\n","1 true 130 bitset\n0\n")}
