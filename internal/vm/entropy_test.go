package vm_test
import "testing"
func TestEntropyModule(t *testing.T){expectOutput(t,"print(entropy.shannon(\"abab\"), entropy.minimum([0,1,2,3]), entropy.normalized(\"aaaa\"), entropy.redundancy(\"aaaa\"))\n","1.0 2.0 0.0 1.0\n")}
