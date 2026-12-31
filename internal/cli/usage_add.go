package cli

import (
	"errors"

	"github.com/spf13/cobra"
	"github.com/volkovku/wip/internal/rpc"
)

func registerUsageAdd(command func(string, string, string, *Operation) *cobra.Command, oneArgument cobra.PositionalArgs) {
	op := &Operation{}
	add := command("usage-add", "usage.add", "Record reported token usage or a coverage gap", op)
	add.Use = "usage-add <report>"
	add.Long = "Submit one JSON report of at most 4096 bytes, or use - for stdin. Supply actor, worker_id, sample_id, revision, observed_at and input_tokens and output_tokens, or a coverage reason. Send before session finish. Exact retries are safe."
	add.Args = oneArgument
	add.Flags().StringVar(&op.SessionID, "session-id", "", "Session UUID")
	add.PreRunE = func(cmd *cobra.Command, args []string) error {
		if err := validateSessionID(op.SessionID); err != nil {
			return err
		}
		if args[0] == "-" {
			op.Stdin = true
			return nil
		}
		var err error
		op.Usage, err = rpc.ParseUsage([]byte(args[0]))
		if err != nil {
			return errors.New("invalid usage report (maximum 4096 bytes)")
		}
		return nil
	}
}
