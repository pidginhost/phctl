package confirm

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestActionYes(t *testing.T) {
	var out bytes.Buffer

	if !Action(strings.NewReader("y\n"), &out, "Continue?") {
		t.Error("expected Action to return true for 'y'")
	}
}

func TestActionYesFull(t *testing.T) {
	var out bytes.Buffer

	if !Action(strings.NewReader("yes\n"), &out, "Continue?") {
		t.Error("expected Action to return true for 'yes'")
	}
}

func TestActionNo(t *testing.T) {
	var out bytes.Buffer

	if Action(strings.NewReader("n\n"), &out, "Continue?") {
		t.Error("expected Action to return false for 'n'")
	}
}

func TestActionEmpty(t *testing.T) {
	var out bytes.Buffer

	if Action(strings.NewReader("\n"), &out, "Continue?") {
		t.Error("expected Action to return false for empty input")
	}
}

func TestPromptLabel(t *testing.T) {
	ask := func(prompt func(io.Reader, io.Writer, string) bool, msg string) string {
		var out bytes.Buffer
		prompt(strings.NewReader("n\n"), &out, msg)
		return out.String()
	}

	if got, want := ask(Action, "Delete server 123?"), "Delete server 123? [y/N]: "; got != want {
		t.Errorf("without a label: %q, want %q", got, want)
	}

	old := Label
	Label = func() string { return "[client-x] " }
	t.Cleanup(func() { Label = old })

	if got, want := ask(Action, "Delete server 123?"), "[client-x] Delete server 123? [y/N]: "; got != want {
		t.Errorf("Action: %q, want %q", got, want)
	}
	if got, want := ask(Local, "Update phctl?"), "Update phctl? [y/N]: "; got != want {
		t.Errorf("Local: %q, want %q", got, want)
	}
}
