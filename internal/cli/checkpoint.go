package cli

import (
	"fmt"
	"github.com/spf13/cobra"
	"github.com/volkovku/wip/internal/rpc"
)

func checkpointCommands(command func(string, string, string, *Operation) *cobra.Command, oneArgument cobra.PositionalArgs) {
	patch := &Operation{Stdin: true}
	cmd := command("checkpoint-patch", "checkpoint.patch", "Update a checkpoint using its current event ID", patch)
	cmd.Use = "checkpoint-patch -"
	cmd.Long = "Read one checkpoint patch from stdin (up to 1 MiB). Supply reporter, revision and if_event_id from the latest checkpoint. Omitted fields survive. Use null to clear a blocker when setting next_action. On conflict, read checkpoint-show and reconcile first."
	cmd.Example = `wip checkpoint-patch - --session-id "$session_id" --json <<'REPORT'
{"reporter":"Ada","revision":1,"if_event_id":41,"next_action":"Run checks","append_check_refs":["log-A"]}
REPORT`
	cmd.Args = oneArgument
	cmd.Flags().StringVar(&patch.SessionID, "session-id", "", "Session UUID")
	cmd.PreRunE = func(cmd *cobra.Command, args []string) error {
		if args[0] != "-" {
			return fmt.Errorf("provide the patch on stdin with -")
		}
		return validateSessionID(patch.SessionID)
	}
	save, show := &Operation{}, &Operation{}
	set := command("checkpoint-set", "checkpoint.set", "Save a session checkpoint", save)
	set.Use = "checkpoint-set <report>"
	set.Args = oneArgument
	set.Flags().StringVar(&save.SessionID, "session-id", "", "Session UUID")
	set.PreRunE = func(cmd *cobra.Command, args []string) error {
		if err := validateSessionID(save.SessionID); err != nil {
			return err
		}
		if args[0] == "-" {
			save.Stdin = true
			return nil
		}
		var err error
		save.Checkpoint, err = rpc.ParseCheckpoint([]byte(args[0]))
		if err != nil {
			return fmt.Errorf("invalid checkpoint report")
		}
		return nil
	}
	read := command("checkpoint-show", "checkpoint.show", "Show the latest checkpoint", show)
	read.Flags().StringVar(&show.SessionID, "session-id", "", "Session UUID")
	read.PreRunE = func(cmd *cobra.Command, args []string) error { return validateSessionID(show.SessionID) }
}
