package vm_test
import ("testing";"agor/internal/parser";"agor/internal/compiler";"agor/internal/vm")
func TestNarrowInteger(t *testing.T){expectOutput(t,"static x: u8 = 255\nstatic y: i16 = -32768\nx = x - 1\nprint(x,y)\n","254 -32768\n")}
func TestNarrowIntegerRejectsOverflow(t *testing.T){for _,s:=range []string{"static x: u8 = 256\n","static x: i8 = 127\nx = 128\n","static x: u32 = -1\n"}{p,e:=parser.Parse(s);if e!=nil{t.Fatal(e)};c,e:=compiler.Compile(p);if e!=nil{t.Fatal(e)};if e=vm.New().Run(c);e==nil{t.Fatalf("accepted %s",s)}}}
