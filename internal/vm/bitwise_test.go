package vm_test
import "testing"
func TestBitwiseOperators(t *testing.T){expectOutput(t,"print(0xff & 0b1010, 5 | 2, 7 ^ 3, ~0, 1 << 8, -8 >> 2, 1 + 2 << 3)\n","10 7 4 -1 256 -2 24\n")}
