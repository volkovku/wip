package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func registerEditor(command func(string, string, string, *Operation) *cobra.Command, validateFlags func(*cobra.Command) error, target **cobra.Command) {
	register := func(name, description, usage string) *cobra.Command {
		op := &Operation{}
		cmd := command(name, strings.Replace(name, "-", ".", 1), description, op)
		cmd.Flags().StringVar(&op.SessionID, "session-id", "", "Session UUID")
		count := len(strings.Fields(usage))
		if count > 0 {
			cmd.Use += " " + usage
		}
		cmd.Args = func(cmd *cobra.Command, args []string) error {
			if err := validateFlags(cmd); err != nil {
				return err
			}
			help, _ := cmd.Flags().GetBool("help")
			if len(args) > count || len(args) != count && !help && cmd != *target {
				return fmt.Errorf("expected %d positional arguments", count)
			}
			return nil
		}
		cmd.PreRunE = func(cmd *cobra.Command, args []string) error {
			if err := validateSessionID(op.SessionID); err != nil {
				return err
			}
			p := &op.Edit
			p.SessionID = op.SessionID
			if name == "task-add" {
				p.ReviewTask, _ = cmd.Flags().GetBool("review-task")
				p.TestingTask, _ = cmd.Flags().GetBool("testing-task")
				for _, field := range []struct {
					name string
					dest *int64
				}{{"review-id", &p.ReviewID}, {"finding", &p.Finding}} {
					if cmd.Flags().Changed(field.name) {
						raw, _ := cmd.Flags().GetString(field.name)
						id, err := positiveID(raw)
						if err != nil {
							return fmt.Errorf("--%s must be a positive decimal integer", field.name)
						}
						*field.dest = id
					}
				}
			}
			if usage == "<item>" {
				item, err := positiveID(args[0])
				if err != nil {
					return fmt.Errorf("item must be a positive decimal integer")
				}
				p.Item = item
				raw, _ := cmd.Flags().GetString("revision")
				revision, err := positiveID(raw)
				if err != nil {
					return fmt.Errorf("--revision must be a positive decimal integer")
				}
				p.Revision = revision
			}
			if usage == "<name>" {
				p.Name = &args[0]
			}
			if cmd.Flags().Changed("new-name") {
				value, _ := cmd.Flags().GetString("new-name")
				p.NewName = &value
			}
			if strings.HasSuffix(usage, "<text>") {
				p.Text = &args[len(args)-1]
			}
			if cmd.Flags().Changed("task-id") {
				raw, _ := cmd.Flags().GetString("task-id")
				id, err := positiveID(raw)
				if err != nil {
					return err
				}
				p.TaskID = id
			}
			if strings.HasPrefix(usage, "<task_id>") || strings.HasPrefix(usage, "<id>") {
				id, err := positiveID(args[0])
				if err != nil {
					if strings.HasPrefix(name, "example-") && strings.HasPrefix(usage, "<id>") {
						return fmt.Errorf("example ID must be a positive decimal integer")
					}
					return fmt.Errorf("task ID must be a positive decimal integer")
				}
				if strings.HasPrefix(usage, "<id>") {
					if strings.HasPrefix(name, "example-") {
						p.ExampleID = id
					} else if strings.HasPrefix(name, "criterion-") {
						p.CriterionID = id
					} else {
						p.RequirementID = id
					}
				} else {
					p.TaskID = id
				}
			}
			if cmd.Flags().Changed("goal") {
				value, _ := cmd.Flags().GetString("goal")
				p.Goal = &value
			}
			if cmd.Flags().Changed("description") {
				value, _ := cmd.Flags().GetString("description")
				p.Description = &value
			}
			if cmd.Flags().Changed("summary") {
				value, _ := cmd.Flags().GetString("summary")
				p.Summary = &value
			}
			if cmd.Flags().Changed("details") {
				value, _ := cmd.Flags().GetString("details")
				p.Details = &value
			}
			if cmd.Flags().Changed("requires") {
				raw, _ := cmd.Flags().GetString("requires")
				requires, err := positiveID(raw)
				if err != nil {
					return fmt.Errorf("requires must be a positive decimal integer")
				}
				p.Requires = requires
			}
			if cmd.Flags().Changed("position") {
				raw, _ := cmd.Flags().GetString("position")
				position, err := positiveID(raw)
				if err != nil {
					return fmt.Errorf("position must be a positive decimal integer")
				}
				p.Position = position
			}
			return p.Validate(op.Method)
		}
		return cmd
	}
	goal := register("plan-edit", "Change the plan goal or description", "")
	goal.Flags().String("goal", "", "Single-line plan goal")
	goal.Flags().String("description", "", "Plan description (empty to clear)")
	addTask := register("task-add", "Append a plan task or track review or repeat final testing", "")
	addTask.Flags().Bool("review-task", false, "Track the current review round or a finding on the approved plan")
	addTask.Flags().Bool("testing-task", false, "Register repeat final testing after corrections with --review-id")
	addTask.Flags().String("review-id", "", "Review decision event ID for a correction or repeat testing")
	addTask.Flags().String("finding", "", "Original finding number for a correction")
	addTask.Flags().String("requires", "", "Prerequisite task ID in the current proposal")
	for _, cmd := range []*cobra.Command{addTask, register("task-edit", "Change a task summary or details", "<task_id>")} {
		cmd.Flags().String("summary", "", "Task summary")
		cmd.Flags().String("details", "", "Task details")
	}
	register("criterion-add", "Add a task criterion", "<task_id> <text>")
	mapping := register("criterion-map", "Assign an unresolved item from plan-validate to a task", "<item>")
	mapping.Flags().String("task-id", "", "Destination task ID")
	mapping.Flags().String("revision", "", "Revision reported by plan-validate")
	register("criterion-list", "List task criteria", "<task_id>")
	register("example-add", "Add a task example", "<task_id> <text>")
	register("example-list", "List task examples", "<task_id>")
	register("example-edit", "Replace a task example", "<id> <text>")
	register("example-delete", "Delete a task example", "<id>")
	register("criterion-edit", "Replace a criterion", "<id> <text>")
	register("criterion-delete", "Delete a criterion", "<id>")
	register("requirement-add", "Add a requirement", "<text>").Flags().String("task-id", "", "Restrict to a task")
	register("requirement-list", "List requirements", "").Flags().String("task-id", "", "Include shared and task requirements")
	register("requirement-edit", "Replace a requirement", "<id> <text>")
	register("requirement-delete", "Delete a requirement", "<id>")
	register("check-delete", "Remove a required check", "<name>").Flags().String("task-id", "", "Select a task instead of the session")
	editCheck := register("check-edit", "Rename a required check", "<name>")
	editCheck.Flags().String("task-id", "", "Select a task instead of the session")
	editCheck.Flags().String("new-name", "", "New check name")
	register("check-list", "List required checks", "").Flags().String("task-id", "", "Select a task instead of the session")
	register("check-add", "Require a check", "<name>").Flags().String("task-id", "", "Select a task instead of the session")
	register("dependency-list", "List direct prerequisites", "<task_id>")
	register("dependency-add", "Add a prerequisite", "<task_id>").Flags().String("requires", "", "Prerequisite task ID")
	register("dependency-remove", "Remove a prerequisite", "<task_id>").Flags().String("requires", "", "Prerequisite task ID")
	register("task-delete", "Remove an inactive task", "<task_id>")
	move := register("task-move", "Change a task's position", "<task_id>")
	move.Flags().String("position", "", "One-based plan position")
}
