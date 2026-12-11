package vm_test
import "testing"
func TestRecoveryInspection(t *testing.T) {
 expectOutput(t,"r = mia_inspect(lambda: 1 / 0)\nprint(r.ok)\nprint(mia_lazy(lambda: 7, lambda: 1 / 0))\nprint(mia_lazy(lambda: 1 / 0, lambda: 42))\nprint(burnout_status().limited)\n","false\n7\n42\nfalse\n")
}
