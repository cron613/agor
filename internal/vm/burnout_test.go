package vm_test
import "testing"
func TestBurnoutBuiltin(t *testing.T){expectOutput(t,"burnout(100)\nburnout(0)\nprint(burnout())\n","0\n")}
