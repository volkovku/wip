package cli

import (
	"fmt"
	"github.com/spf13/cobra"
	"github.com/volkovku/wip/internal/rpc"
)

func checkpointCommands(command func(string, string, string, *Operation) *cobra.Command, oneArgument cobra.PositionalArgs) {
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
