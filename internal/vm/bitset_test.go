package vm_test
import "testing"
func TestBitset(t *testing.T){expectOutput(t,"b = bits.bitset(130)\nb.set(129)\nb.set(64)\nb.toggle(64)\nprint(b.count(), b.test(129), len(b), type(b))\nb.reset()\nprint(b.count())\n","1 true 130 bitset\n0\n")}

func TestBitsetCombine(t *testing.T){expectOutput(t,"a = bits.bitset(65)\nb = bits.bitset(65)\na.set(0)\na.set(64)\nb.set(64)\nprint(a.intersection(b).count(), a.union(b).count(), a.xor(b).count(), a.difference(b).count(), a.invert().count(), a.count())\n","1 2 1 1 63 2\n")}
