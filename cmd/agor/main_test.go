package main

import "testing"

func TestParseExecutionArgs(t *testing.T) {
	file, steps, err := parseExecutionArgs("run", []string{"--max-steps", "120", "program.agor"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if file != "program.agor" || steps != 120 {
		t.Fatalf("got file=%q steps=%d, want program.agor/120", file, steps)
	}

	file, steps, err = parseExecutionArgs("exec", []string{"program.agorc", "--max-steps", "0"})
	if err != nil || file != "program.agorc" || steps != 0 {
		t.Fatalf("zero budget should remain unlimited: file=%q steps=%d err=%v", file, steps, err)
	}
}

func TestParseExecutionArgsRejectsInvalidInput(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"program.agor", "--unknown"},
		{"program.agor", "--max-steps"},
		{"program.agor", "--max-steps", "-1"},
		{"a.agor", "b.agor"},
	} {
		if _, _, err := parseExecutionArgs("run", args); err == nil {
			t.Fatalf("expected an error for args %q", args)
		}
	}
}
