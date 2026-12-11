package vm_test

import (
	"bytes"
	"strings"
	"testing"

	"agor/internal/builtins"
	"agor/internal/compiler"
	"agor/internal/parser"
	"agor/internal/vm"
)

func TestEnvironmentPathAndDatetimeModules(t *testing.T) {
	src := `print(type(os.getcwd()))
print(os.getenv("AGOR_VARIABLE_THAT_SHOULD_NOT_EXIST", "fallback"))
print(pathlib.name(pathlib.Path("folder/file.txt")))
print(pathlib.parent("folder/file.txt"))
print(pathlib.suffix("folder/file.txt"))
print(pathlib.stem("folder/file.txt"))
print(pathlib.join("folder", "sub", "file.txt"))
print(sys.implementation)
print(datetime.today()["year"] > 2000)
print(datetime.from_timestamp(0)["unix"])
`
	prog, err := parser.Parse(src)
	if err != nil { t.Fatalf("parse error: %v", err) }
	chunk, err := compiler.Compile(prog)
	if err != nil { t.Fatalf("compile error: %v", err) }
	var out bytes.Buffer
	v := vm.New()
	builtins.Install(v, &out, strings.NewReader(""))
	if err := v.Run(chunk); err != nil { t.Fatalf("runtime error: %v", err) }
	got := out.String()
	for _, expected := range []string{"string\n", "fallback\n", "file.txt\n", "folder\n", ".txt\n", "file\n", "folder/sub/file.txt\n", "Agor\n", "true\n", "0\n"} {
		if !strings.Contains(got, expected) { t.Errorf("output %q does not contain %q", got, expected) }
	}
}

func TestOSListdirAndPathPredicates(t *testing.T) {
	src := `print(os.isdir("."))
print(os.exists("."))
print(pathlib.is_dir("."))
print(pathlib.is_file("vm_test.go"))
print(len(os.listdir(".")) > 0)
`
	prog, err := parser.Parse(src)
	if err != nil { t.Fatalf("parse error: %v", err) }
	chunk, err := compiler.Compile(prog)
	if err != nil { t.Fatalf("compile error: %v", err) }
	var out bytes.Buffer
	v := vm.New()
	builtins.Install(v, &out, strings.NewReader(""))
	if err := v.Run(chunk); err != nil { t.Fatalf("runtime error: %v", err) }
	if got, want := out.String(), "true\ntrue\ntrue\ntrue\ntrue\n"; got != want {
		t.Fatalf("unexpected output\ngot: %q\nwant: %q", got, want)
	}
}
