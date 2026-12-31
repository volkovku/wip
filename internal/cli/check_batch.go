package cli

import (
	"fmt"
	"github.com/spf13/cobra"
)

func checkBatchCommand(command func(string, string, string, *Operation) *cobra.Command, oneArgument cobra.PositionalArgs) {
	op := &Operation{Stdin: true}
	cmd := command("check-batch", "check.batch", "Submit related check reports from stdin", op)
	cmd.Use = "check-batch - [--task-id N --if-version N]"
	cmd.Long = "Read one JSON document from stdin (up to 1 MiB) with key, revision, source_revision, source_digest and 1 to 64 reports. Use the approved names and the verified source. For repeat testing, set testing_step_id once at the top level and use reporter tdd on every item. Task reports require both --task-id and --if-version and omit testing_step_id. A failed check is valid evidence. After a lost response, replay the identical submission with its original key and selectors."
	cmd.Example = `wip check-batch - --session-id "$session_id" --json <<'REPORT'
{"key":"build-1","revision":1,"source_revision":"base","source_digest":"A","reports":[{"reporter":"Ada","name":"Build","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:00:08Z"}]}
REPORT`
	cmd.Args = oneArgument
	cmd.Flags().StringVar(&op.SessionID, "session-id", "", "Session UUID")
	cmd.Flags().String("task-id", "", "Task ID")
	cmd.Flags().String("if-version", "", "Expected task version")
	cmd.PreRunE = func(cmd *cobra.Command, args []string) error {
		if err := validateSessionID(op.SessionID); err != nil {
			return err
		}
		if args[0] != "-" {
			return fmt.Errorf("provide the batch on stdin with -")
		}
		if cmd.Flags().Changed("task-id") {
			id, err := positiveID(cmd.Flags().Lookup("task-id").Value.String())
			if err != nil {
				return fmt.Errorf("--task-id must be a positive decimal integer")
			}
			op.TaskID = &id
		}
		if cmd.Flags().Changed("if-version") {
			version, err := positiveID(cmd.Flags().Lookup("if-version").Value.String())
			if err != nil {
				return fmt.Errorf("--if-version must be a positive decimal integer")
			}
			op.IfVersion = &version
		}
		return nil
	}
}
