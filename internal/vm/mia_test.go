package vm_test
import "testing"
func TestMiaRecovery(t *testing.T){expectOutput(t,"print(mia(lambda: 1 / 0, 42))\nprint(mia(lambda: 7, 0))\nprint(9)\n","42\n7\n9\n")}
