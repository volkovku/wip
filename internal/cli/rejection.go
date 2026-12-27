package cli

import (
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// Cobra may stop at an invalid flag before reaching the session selector.
func rejectedOperation(cmd *cobra.Command, args []string) Operation {
	op := Operation{Command: cmd.Name()}
	if cmd.Flags().Lookup("session-id") == nil {
		return op
	}
	var positionals []string
	var selectors, taskFlags int
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positionals = append(positionals, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "--") {
			if !strings.HasPrefix(arg, "-") {
				positionals = append(positionals, arg)
			}
			continue
		}
		name, value, assigned := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		flag := cmd.Flags().Lookup(name)
		if flag == nil {
			continue
		}
		if !assigned && flag.NoOptDefVal == "" && i+1 < len(args) {
			i++
			value = args[i]
		}
		switch name {
		case "session-id":
			selectors++
			op.SessionID = value
		case "task-id":
			taskFlags++
			if id, err := positiveID(value); err == nil {
				op.TaskID = &id
			}
		case "commands":
			op.Commands = !assigned
			if assigned {
				op.Commands, _ = strconv.ParseBool(value)
			}
		}
	}
	if selectors != 1 || validateSessionID(op.SessionID) != nil {
		op.SessionID = ""
	}
	if taskFlags > 1 {
		op.TaskID = nil
	}
	if len(positionals) > 0 {
		if id, err := positiveID(positionals[0]); err == nil {
			switch {
			case op.Command == "step-finish":
				op.StepID = id
			case strings.HasPrefix(op.Command, "task-") || op.Command == "session-history":
				op.TaskID = &id
			}
		}
	}
	return op
}
