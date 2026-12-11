package vm_test
import "testing"
func TestStorage(t *testing.T){
 expectOutput(t,"a = cell(10)\nprint(a.increment())\nb = adaptive(1)\nb.static(\"int\")\nb.dynamic()\nb.set(\"ok\")\nprint(b.get())\nh = history(1,3)\nh.set(2)\nh.set(3)\nh.undo()\nprint(h.get())\nc = bounded_value(5,0,10)\nc.set(8)\nprint(c.get())\n","11\nok\n2\n8\n")
}
