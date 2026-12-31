package cli

import (
	"errors"

	"github.com/spf13/cobra"
)

func registerUsageRead(command func(string, string, string, *Operation) *cobra.Command) {
	summary := &Operation{}
	read := command("usage-summary", "usage.summary", "Show reported token usage and cache coverage", summary)
	read.Long = "Show reported usage, cache coverage, peak input, five largest known uncached requests and up to 20 groups per dimension. Missing usage is unknown."
	read.Flags().StringVar(&summary.SessionID, "session-id", "", "Session UUID")
	read.PreRunE = func(cmd *cobra.Command, args []string) error { return validateSessionID(summary.SessionID) }
	op := &Operation{}
	list := command("usage-list", "usage.list", "List reported samples or usage groups", op)
	list.Long = "Page usage samples or groups with --offset and --limit. Use --worker-id and --sample-id together for exact lookup. Totals cover the whole session."
	list.Flags().StringVar(&op.SessionID, "session-id", "", "Session UUID")
	list.Flags().StringVar(&op.UsageSelector.Group, "group", "", "Group by actor, worker, task, stage or excluded")
	list.Flags().Int64Var(&op.UsageSelector.Offset, "offset", 0, "Number of entries to skip")
	list.Flags().Int64Var(&op.UsageSelector.Limit, "limit", 20, "Entries per page (1–100)")
	list.Flags().StringVar(&op.UsageSelector.WorkerID, "worker-id", "", "Worker ID for exact lookup")
	list.Flags().StringVar(&op.UsageSelector.SampleID, "sample-id", "", "Sample ID for exact lookup")
	list.PreRunE = func(cmd *cobra.Command, args []string) error {
		if err := validateSessionID(op.SessionID); err != nil {
			return err
		}
		op.UsageSelector.SessionID = op.SessionID
		for _, name := range []string{"group", "worker-id", "sample-id"} {
			if cmd.Flags().Changed(name) && cmd.Flags().Lookup(name).Value.String() == "" {
				return errors.New("empty usage selector")
			}
		}
		if !op.UsageSelector.Valid() {
			return errors.New("invalid usage selector. Check the group, offset, limit or worker and sample IDs")
		}
		return nil
	}
}
