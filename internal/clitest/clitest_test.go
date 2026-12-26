package clitest

import (
	"testing"

	"github.com/spf13/cobra"
)

func TestRunDoesNotReplayForcedCommand(t *testing.T) {
	runs := 0
	command := &cobra.Command{
		Use: "power",
		Run: func(*cobra.Command, []string) { runs++ },
	}
	_, _, _, err := Run(t, command, "", Answer(200, "{}"), "5", "--force")
	if err != nil || runs != 1 {
		t.Fatalf("first execution: runs = %d, err = %v", runs, err)
	}

	// Execute always delegates to the root, even when called on a child.
	if err := command.Root().Execute(); err != nil {
		t.Fatal(err)
	}
	if runs != 1 {
		t.Fatalf("the root replayed the previous command, got %d runs", runs)
	}
}

func TestRunLeavesSiblingFlagsAlone(t *testing.T) {
	command := &cobra.Command{Use: "compute"}
	power := &cobra.Command{Use: "power", Run: func(*cobra.Command, []string) {}}
	gateway := &cobra.Command{Use: "gateway"}
	ports := gateway.Flags().StringSlice("ports", nil, "")
	command.AddCommand(power, gateway)

	if _, _, _, err := Run(t, command, "", Answer(200, "{}"), "power"); err != nil {
		t.Fatal(err)
	}
	if len(*ports) != 0 {
		t.Fatalf("power changed gateway ports to %q", *ports)
	}
}
