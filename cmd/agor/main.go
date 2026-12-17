// Command agor is the Agor language CLI: run source directly, build it
// ahead of time to a .agorc bytecode file, execute a prebuilt .agorc, or
// start an interactive REPL.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"agor/internal/bytecode"
	"agor/internal/checker"
	"agor/internal/compiler"
	"agor/internal/ir"
	"agor/internal/parser"
	"agor/internal/vm"

	"agor/internal/builtins"
)

var version = "dev" // Set at release time with: -ldflags "-X main.version=vX.Y.Z"

const usage = `Agor - a small, Python-like language with a bytecode VM.

Usage:
  agor run <file.agor> [--max-steps N]   parse, compile, and run source
  agor build <file.agor> [-o FILE]       compile source to a .agorc file
  agor exec <file.agorc> [--max-steps N] run a compiled bytecode file
  agor check <file.agor> [--quiet]       report static-analysis issues
  agor irdump <file.agor>                print internal/ir's IR for source (Phase 1, analysis only)
  agor repl                              start the interactive shell
  agor version                           print the CLI version
  agor help [command]                    print this help text

Options:
  --max-steps N   abort execution after N VM instructions (0 = unlimited)
  -o, --output    bytecode output file for build
  -q, --quiet     check: suppress normal success output
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(1)
	}

	var err error
	switch os.Args[1] {
	case "run":
		err = cmdRun(os.Args[2:])
	case "build":
		err = cmdBuild(os.Args[2:])
	case "exec":
		err = cmdExec(os.Args[2:])
	case "check":
		err = cmdCheck(os.Args[2:])
	case "irdump":
		err = cmdIRDump(os.Args[2:])
	case "repl":
		err = cmdRepl()
	case "version", "--version", "-v":
		fmt.Println(version)
		return
	case "-h", "--help", "help":
		fmt.Print(usage)
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", os.Args[1], usage)
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "agor: "+err.Error())
		os.Exit(1)
	}
}

func newVM(maxSteps int64) *vm.VM {
	v := vm.New()
	v.MaxSteps = maxSteps
	builtins.Install(v, os.Stdout, os.Stdin)
	return v
}

func compileFile(path string) (*bytecode.Chunk, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	prog, err := parser.Parse(string(src))
	if err != nil {
		return nil, err
	}
	return compiler.Compile(prog)
}

func cmdRun(args []string) error {
	file, maxSteps, err := parseExecutionArgs("run", args)
	if err != nil {
		return err
	}
	chunk, err := compileFile(file)
	if err != nil {
		return err
	}
	return newVM(maxSteps).Run(chunk)
}

func cmdBuild(args []string) error {
	var in, out string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-o", "--output":
			if i+1 >= len(args) || args[i+1] == "" {
				return fmt.Errorf("build: %s requires an output path", args[i])
			}
			i++
			out = args[i]
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("build: unknown option %q", args[i])
			}
			if in != "" {
				return fmt.Errorf("usage: agor build <file.agor> [-o FILE]")
			}
			in = args[i]
		}
	}
	if in == "" {
		return fmt.Errorf("usage: agor build <file.agor> [-o FILE]")
	}
	if out == "" {
		out = strings.TrimSuffix(in, filepath.Ext(in)) + ".agorc"
	}
	chunk, err := compileFile(in)
	if err != nil {
		return err
	}
	if err := chunk.WriteFile(out); err != nil {
		return err
	}
	fmt.Printf("built %s -> %s\n", in, out)
	return nil
}

// cmdCheck statically analyzes a file and reports every issue found
// (undefined names, arity mismatches, misplaced break/continue, ...)
// without compiling or running it — see internal/checker.
func cmdCheck(args []string) error {
	quiet := false
	var file string
	for _, arg := range args {
		switch arg {
		case "-q", "--quiet":
			quiet = true
		default:
			if strings.HasPrefix(arg, "-") {
				return fmt.Errorf("check: unknown option %q", arg)
			}
			if file != "" {
				return fmt.Errorf("usage: agor check <file.agor> [--quiet]")
			}
			file = arg
		}
	}
	if file == "" {
		return fmt.Errorf("usage: agor check <file.agor> [--quiet]")
	}
	src, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	prog, err := parser.Parse(string(src))
	if err != nil {
		return err
	}
	issues := checker.Check(prog)
	if len(issues) == 0 {
		if !quiet {
			fmt.Println("no issues found")
		}
		return nil
	}
	errCount := 0
	for _, iss := range issues {
		fmt.Println(iss.Error())
		if iss.Severity == checker.SeverityError {
			errCount++
		}
	}
	if errCount > 0 {
		return fmt.Errorf("%d error(s), %d warning(s)", errCount, len(issues)-errCount)
	}
	fmt.Printf("%d warning(s)\n", len(issues))
	return nil
}

// cmdIRDump parses and lowers a file to internal/ir's IR and prints it --
// a read-only pipeline tap like cmdCheck, not a new execution path.
// internal/compiler and internal/vm are untouched by this command; see
// internal/ir's package doc for why the IR doesn't feed execution yet.
func cmdIRDump(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: agor irdump <file.agor>")
	}
	src, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	prog, err := parser.Parse(string(src))
	if err != nil {
		return err
	}
	mod, err := ir.Build(prog)
	if err != nil {
		return err
	}
	fmt.Print(ir.DumpModule(mod))
	return nil
}

func cmdExec(args []string) error {
	file, maxSteps, err := parseExecutionArgs("exec", args)
	if err != nil {
		return err
	}
	chunk, err := bytecode.ReadFile(file)
	if err != nil {
		return err
	}
	return newVM(maxSteps).Run(chunk)
}

// parseExecutionArgs accepts an input file and an optional instruction
// budget in either order, while rejecting unknown or silently ignored flags.
func parseExecutionArgs(command string, args []string) (file string, maxSteps int64, err error) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--max-steps":
			if i+1 >= len(args) {
				return "", 0, fmt.Errorf("%s: --max-steps requires a non-negative integer", command)
			}
			i++
			maxSteps, err = strconv.ParseInt(args[i], 10, 64)
			if err != nil || maxSteps < 0 {
				return "", 0, fmt.Errorf("%s: --max-steps must be a non-negative integer", command)
			}
		case "--":
			if i+1 >= len(args) || file != "" || i+2 != len(args) {
				return "", 0, fmt.Errorf("usage: agor %s <file> [--max-steps N]", command)
			}
			file = args[i+1]
			i = len(args)
		default:
			if strings.HasPrefix(arg, "-") {
				return "", 0, fmt.Errorf("%s: unknown option %q", command, arg)
			}
			if file != "" {
				return "", 0, fmt.Errorf("usage: agor %s <file> [--max-steps N]", command)
			}
			file = arg
		}
	}
	if file == "" {
		return "", 0, fmt.Errorf("usage: agor %s <file> [--max-steps N]", command)
	}
	return file, maxSteps, nil
}

// replKeywords/replBuiltins are the fixed part of Tab-completion's
// candidate list; replCompleter adds whatever globals exist in the
// session so far on top of these.
var replKeywords = []string{
	"func", "proc", "lambda", "if", "elif", "else", "while", "for", "in", "return",
	"true", "false", "none", "and", "or", "not", "break", "continue",
	"spawn", "memo",
}

var replBuiltins = []string{
	"print", "len", "range", "random", "input", "str", "int", "float", "clock", "clock_start", "clock_stop", "type", "math", "statistics", "json", "os", "pathlib", "sys", "datetime", "re", "collections", "string", "itertools",
}

func replCompleter(gt *bytecode.GlobalTable) func(string) []string {
	return func(prefix string) []string {
		seen := map[string]bool{}
		var out []string
		add := func(name string) {
			if strings.HasPrefix(name, prefix) && !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
		for _, k := range replKeywords {
			add(k)
		}
		for _, b := range replBuiltins {
			add(b)
		}
		for _, g := range gt.Names() {
			add(g)
		}
		sort.Strings(out)
		return out
	}
}

// replHistoryPath is where completed lines are persisted between REPL
// sessions; falls back to the current directory if the home directory
// can't be determined.
func replHistoryPath() string {
	dir, err := os.UserHomeDir()
	if err != nil {
		return ".agor_history"
	}
	return filepath.Join(dir, ".agor_history")
}

func cmdRepl() error {
	fmt.Println("Agor REPL. Blank line runs the buffered input. Ctrl+D to exit, Ctrl+C clears the current input. Tab completes, ↑/↓ recall history.")
	v := vm.New()
	// One GlobalTable lives for the whole session so a name defined in an
	// earlier input keeps the same global slot in later ones.
	gt := bytecode.NewGlobalTable()

	// Shared between the line editor's own raw-mode reads and the
	// input() builtin's reads (both ultimately read os.Stdin) so neither
	// one can buffer-ahead bytes the other one needed — see
	// lineEditor's doc comment.
	stdin := bufio.NewReader(os.Stdin)
	builtins.Install(v, os.Stdout, stdin)

	le := newLineEditor(stdin, replHistoryPath(), replCompleter(gt))
	var buf strings.Builder
	prompt := ">>> "

	for {
		line, err := le.ReadLine(prompt)
		if err != nil {
			if errors.Is(err, errInterrupted) {
				buf.Reset()
				prompt = ">>> "
				continue
			}
			fmt.Println()
			return nil
		}
		le.appendHistory(line)
		if strings.TrimSpace(line) == "" {
			if buf.Len() == 0 {
				continue
			}
			src := buf.String()
			buf.Reset()
			prompt = ">>> "
			runREPLSource(v, gt, src)
			continue
		}
		buf.WriteString(line)
		buf.WriteString("\n")
		prompt = "... "
	}
}

func runREPLSource(v *vm.VM, gt *bytecode.GlobalTable, src string) {
	prog, err := parser.Parse(src)
	if err != nil {
		fmt.Fprintln(os.Stderr, "parse error: "+err.Error())
		return
	}
	chunk, err := compiler.CompileREPL(prog, gt)
	if err != nil {
		fmt.Fprintln(os.Stderr, "compile error: "+err.Error())
		return
	}
	if err := v.Run(chunk); err != nil {
		fmt.Fprintln(os.Stderr, "runtime error: "+err.Error())
		return
	}
	// Mirrors Python's REPL: a bare expression's value is echoed, but not
	// when it's none (so `print(x)` doesn't also print a spurious "none").
	if top, ok := v.StackTop(); ok && top != nil {
		fmt.Println(vm.ToDisplayString(top))
	}
}
