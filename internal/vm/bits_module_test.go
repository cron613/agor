package vm_test
import "testing"
func TestBitsModule(t *testing.T){expectOutput(t,"print(bits.popcount(-1), bits.clz(1), bits.ctz(8), bits.rotl(1, 4), bits.extract(178, 2, 4), bits.insert(0, 3, 4, 2))\n","64 63 3 16 12 48\n")}
