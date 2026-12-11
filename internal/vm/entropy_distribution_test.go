package vm_test
import "testing"
func TestEntropyDistributions(t *testing.T){expectOutput(t,"p = [0.5,0.5]\nq = [1.0,0.0]\nprint(entropy.distribution(p), entropy.cross(p,p), entropy.kl(p,p), entropy.js(p,p), entropy.total_variation(p,q), entropy.renyi(p,2))\nprint(entropy.histogram(\"aba\")[97])\n","1.0 1.0 0.0 0.0 0.5 1.0\n2\n")}
