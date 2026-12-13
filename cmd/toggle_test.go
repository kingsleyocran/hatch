package cmd

import "testing"

func TestIsValidState(t *testing.T) {
	for _, s := range []string{"auto", "on", "off"} {
		if !isValidState(s) {
			t.Errorf("isValidState(%q) = false, want true", s)
		}
	}
	for _, s := range []string{"", "ON", "live", "bogus"} {
		if isValidState(s) {
			t.Errorf("isValidState(%q) = true, want false", s)
		}
	}
}

func TestToggleRejectsWrongArgCount(t *testing.T) {
	if err := toggleCmd.Args(toggleCmd, []string{"only-one"}); err == nil {
		t.Error("expected error for a single argument")
	}
	if err := toggleCmd.Args(toggleCmd, []string{"a", "on", "extra"}); err == nil {
		t.Error("expected error for three arguments")
	}
}
