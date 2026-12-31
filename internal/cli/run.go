package cli

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"uuid"

	"github.com/spf13/cobra"
	"github.com/volkovku/wip/internal/rpc"
)

// Operation carries validated CLI inputs. Local startup has an empty Method.
type Operation struct {
	View          string
	Stats         rpc.StatsParams
	Usage         rpc.UsageReport
	UsageSelector rpc.UsageSelector
	Answers       bool
	Activity      string
	Edit          rpc.PlanEdit
	Text          string
	Commands      bool
	Stdin         bool
	Report        *rpc.Handoff
	Check         rpc.CheckReport
	Review        *rpc.ReviewReport
	Checkpoint    *rpc.CheckpointReport
	Reason        string
	Actor         string
	Delivery      string
	DeliveryTask  *int64
	ReviewTask    *int64
	TestingTask   *int64
	PlanFile      string
	Revision      *int64
	IfVersion     *int64
	StepID        int64
	Outcome       string
	Name          string
	TaskID        *int64
	Command       string
	Method        string
	JSON          bool
	ProjectID     string
	Issue         string
	Branch        string
	WorkingTree   string
	SessionID     string
}

const usage = `Usage:
  {{if .HasAvailableSubCommands}}{{.CommandPath}} <command> [flags]{{else}}{{.UseLine}}{{end}}
{{if .HasAvailableSubCommands}}
Available Commands:{{range .Commands}}{{if .IsAvailableCommand}}
  {{rpad .Name .NamePadding}} {{.Short}}{{end}}{{end}}

Use "wip <command> --help" for command details.
{{end}}
Flags:
{{.LocalFlags.FlagUsages}}`

// Run handles one invocation and returns its process exit code.
func Run(args []string, out, diagnostics io.Writer, execute func(Operation) error) int {
	return RunWithReporting(args, out, diagnostics, execute, nil)
}

func RunWithReporting(args []string, out, diagnostics io.Writer, execute func(Operation) error, report func(Operation)) int {
	root := &cobra.Command{
		Use:           "wip",
		Short:         "Track agent work.",
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE:          func(cmd *cobra.Command, args []string) error { return cmd.Help() },
	}
	root.SetOut(out)
	root.SetErr(diagnostics)
	// A nil slice would make Cobra read the process arguments.
	root.SetArgs(append([]string{}, args...))
	root.SetUsageTemplate(usage)
	// Cobra handles help before checking positionals. Validate argument structure
	// before writing help, while leaving required options to PreRunE.
	var helpErr error
	showHelp := root.HelpFunc()
	root.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		if cmd == root {
			helpErr = cobra.NoArgs(cmd, cmd.Flags().Args())
		} else {
			helpErr = cmd.ValidateArgs(cmd.Flags().Args())
		}
		if helpErr == nil {
			showHelp(cmd, args)
		}
	})
	validateFlags := func(cmd *cobra.Command) error {
		// pflag silently skips -test.*. Reject it as a flag but preserve it as a value.
		step := cmd.Name() == "step-start" || cmd.Name() == "step-finish"
		seen := map[string]bool{}
		for i := 1; i < len(args); i++ {
			if args[i] == "--" {
				break
			}
			if args[i] == "-" && step {
				return fmt.Errorf("use -- before a step name beginning with a dash")
			}
			if strings.HasPrefix(args[i], "-test.") {
				return fmt.Errorf("unknown flag %q", args[i])
			}
			if cmd.Flags().Lookup("session-id") != nil || strings.HasPrefix(cmd.Name(), "password-") {
				name, _, _ := strings.Cut(args[i], "=")
				if strings.HasPrefix(cmd.Name(), "password-") && strings.HasPrefix(name, "-hh") {
					return fmt.Errorf("specify each flag only once")
				}
				if name == "-h" {
					name = "--help"
				}
				if seen[name] {
					return fmt.Errorf("specify each flag only once")
				}
				if strings.HasPrefix(name, "--") {
					seen[name] = true
				}
			}
			if !strings.HasPrefix(args[i], "--") {
				continue
			}
			if flag := cmd.Flags().Lookup(strings.TrimPrefix(args[i], "--")); flag != nil && flag.NoOptDefVal == "" {
				if cmd.Flags().Lookup("session-id") != nil && missingFlagValue(args, i) {
					return fmt.Errorf("provide a value for %s or use %s=<text> for values starting with --", args[i], args[i])
				}
				i++
			}
		}
		return nil
	}
	var target *cobra.Command
	root.SetHelpCommand(&cobra.Command{
		Use:    "help",
		Hidden: true,
		Args: func(cmd *cobra.Command, positionals []string) error {
			if err := validateFlags(cmd); err != nil {
				return err
			}
			if err := cobra.MaximumNArgs(1)(cmd, positionals); err != nil {
				return err
			}
			var err error
			target, _, err = root.Find(positionals)
			if err != nil {
				return err
			}
			if len(positionals) > 0 && target == root {
				return fmt.Errorf("unknown command %q", positionals[0])
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			target.InitDefaultHelpFlag()
			return target.Help()
		},
	})
	root.CompletionOptions.DisableDefaultCmd = true

	code := 2
	command := func(name, method, description string, op *Operation) *cobra.Command {
		op.Command = name
		op.Method = method
		cmd := &cobra.Command{
			Use:   name,
			Short: description,
			Long:  description + ".",
			Args: func(cmd *cobra.Command, positionals []string) error {
				if err := validateFlags(cmd); err != nil {
					return err
				}
				return cobra.NoArgs(cmd, positionals)
			},
			RunE: func(cmd *cobra.Command, args []string) error {
				code = 1
				return execute(*op)
			},
		}
		cmd.Flags().BoolVar(&op.JSON, "json", false, "Print JSON output")
		root.AddCommand(cmd)
		return cmd
	}
	registerEditor(command, validateFlags, &target)
	command("password-status", "", "Show saved dashboard protection", &Operation{})
	command("password-clear", "", "Disable dashboard protection", &Operation{})
	set := &Operation{}
	password := command("password-set", "", "Set the dashboard password", set)
	password.Flags().BoolVar(&set.Stdin, "stdin", false, "Read one line from redirected input")
	command("server-start", "", "Start the local server", &Operation{})
	command("server-state", "server.state", "Show local server state", &Operation{})
	stop := command("server-stop", "server.stop", "Stop the local server", &Operation{})
	stop.Aliases = []string{"servser-stop"}
	command("project-list", "project.list", "List projects", &Operation{})
	list := &Operation{}
	sessions := command("session-list", "session.list", "List sessions", list)
	sessions.Flags().StringVar(&list.ProjectID, "project-id", "", "Filter by exact project ID")
	sessions.PreRunE = func(cmd *cobra.Command, args []string) error {
		if cmd.Flags().Changed("project-id") && strings.TrimSpace(list.ProjectID) == "" {
			return fmt.Errorf("--project-id cannot be blank")
		}
		return nil
	}

	start := &Operation{}
	create := command("session-start", "session.start", "Start a session", start)
	create.Aliases = []string{"start-session"}
	create.Flags().StringVar(&start.ProjectID, "project-id", "", "Project ID")
	create.Flags().StringVar(&start.Issue, "issue", "", "Issue text, HTTP(S) URL or explicit file path (up to 1 MiB)")
	create.Flags().StringVar(&start.Branch, "branch", "", "Branch name")
	create.Flags().StringVar(&start.WorkingTree, "working-tree", "", "Worktree label")
	create.PreRunE = func(cmd *cobra.Command, args []string) error {
		for _, name := range []string{"project-id", "issue", "branch", "working-tree"} {
			if strings.TrimSpace(cmd.Flags().Lookup(name).Value.String()) == "" {
				return fmt.Errorf("--%s is required and cannot be blank", name)
			}
		}
		return nil
	}

	step := &Operation{}
	open := command("step-start", "step.start", "Start a named step or a selected task attempt", step)
	open.Long = "For repeat final testing use the selected task ID and exact summary from session-next --json. Use --testing-task with --actor tdd. For a retry keep the task ID and start a fresh step."
	open.Use = "step-start <name>"
	open.Flags().StringVar(&step.SessionID, "session-id", "", "Session UUID")
	open.Flags().String("task-id", "", "Open task ID in the selected session")
	open.Flags().String("delivery-task", "", "Delivery task ID from the current final review")
	open.Flags().String("review-task", "", "Review round or correction task ID")
	open.Flags().String("testing-task", "", "Repeat final testing task ID (requires --actor tdd)")
	open.Flags().StringVar(&step.Actor, "actor", "", "Actor for a delivery, review or testing attempt")
	oneArgument := func(cmd *cobra.Command, args []string) error {
		if err := validateFlags(cmd); err != nil {
			return err
		}
		help, _ := cmd.Flags().GetBool("help")
		if len(args) > 1 || len(args) == 0 && !help && cmd != target {
			return fmt.Errorf("expected one positional argument")
		}
		return nil
	}
	taskWrite := func(name, method, description string, op *Operation) *cobra.Command {
		cmd := command(name, method, description, op)
		cmd.Use = name + " <task_id>"
		cmd.Flags().StringVar(&op.SessionID, "session-id", "", "Session UUID")
		if name != "task-handoff" && name != "task-check" {
			cmd.Flags().StringVar(&op.Actor, "actor", "", "Actor name (default agent)")
		}
		cmd.Flags().String("if-version", "", "Require this task version")
		cmd.Args = oneArgument
		cmd.PreRunE = func(cmd *cobra.Command, args []string) error {
			id, err := positiveID(args[0])
			if err != nil {
				return fmt.Errorf("task ID must be a positive decimal integer")
			}
			if cmd.Flags().Changed("actor") && !rpc.ValidActor(op.Actor) {
				return fmt.Errorf("--actor must be a nonblank name without controls")
			}
			if cmd.Flags().Changed("if-version") {
				version, _ := cmd.Flags().GetString("if-version")
				v, err := positiveID(version)
				if err != nil {
					return fmt.Errorf("--if-version must be a positive decimal integer")
				}
				op.IfVersion = &v
			}
			op.TaskID = &id
			return validateSessionID(op.SessionID)
		}
		return cmd
	}
	taskWrite("task-start", "task.start", "Claim a task and open an implementation step", &Operation{})
	taskWrite("task-done", "task.done", "Complete a task", &Operation{})
	taskWithReason := func(name, method, description string) {
		op := &Operation{}
		cmd := taskWrite(name, method, description, op)
		cmd.Flags().StringVar(&op.Reason, "reason", "", "Reason for this change")
		validate := cmd.PreRunE
		cmd.PreRunE = func(cmd *cobra.Command, args []string) error {
			if err := validate(cmd, args); err != nil {
				return err
			}
			return rpc.ValidateReason(op.Reason)
		}
	}
	taskWithReason("task-block", "task.block", "Block a task")
	taskWithReason("task-reopen", "task.reopen", "Reopen a completed task")
	taskWrite("task-unblock", "task.unblock", "Clear a manual task block", &Operation{})
	handoff := &Operation{}
	handoffCmd := taskWrite("task-handoff", "task.handoff", "Save a task handoff", handoff)
	handoffCmd.Use = "task-handoff <task_id> <report>"
	handoffCmd.Args = func(cmd *cobra.Command, args []string) error {
		if err := validateFlags(cmd); err != nil {
			return err
		}
		help, _ := cmd.Flags().GetBool("help")
		if len(args) > 2 || len(args) != 2 && !help && cmd != target {
			return fmt.Errorf("expected a task ID and report")
		}
		return nil
	}
	validateHandoff := handoffCmd.PreRunE
	handoffCmd.PreRunE = func(cmd *cobra.Command, args []string) error {
		if err := validateHandoff(cmd, args); err != nil {
			return err
		}
		if args[1] == "-" {
			handoff.Stdin = true
			return nil
		}
		report, err := rpc.ParseHandoff([]byte(args[1]))
		if err != nil {
			return fmt.Errorf("invalid handoff report")
		}
		handoff.Report = report
		return nil
	}
	check := &Operation{}
	checkCmd := taskWrite("task-check", "task.check", "Save an agent's task check report", check)
	checkCmd.Use = "task-check <task_id> <report>"
	checkCmd.Args = handoffCmd.Args
	validateCheck := checkCmd.PreRunE
	checkCmd.PreRunE = func(cmd *cobra.Command, args []string) error {
		if err := validateCheck(cmd, args); err != nil {
			return err
		}
		return check.readCheck(args[1])
	}
	taskReview := &Operation{}
	taskReviewCmd := command("task-review", "task.review", "Request or record a task review", taskReview)
	taskReviewCmd.Use = "task-review <task_id> <report>"
	taskReviewCmd.Flags().StringVar(&taskReview.SessionID, "session-id", "", "Session UUID")
	taskReviewCmd.Args = handoffCmd.Args
	taskReviewCmd.PreRunE = func(cmd *cobra.Command, args []string) error {
		id, err := positiveID(args[0])
		if err != nil {
			return fmt.Errorf("task ID must be a positive decimal integer")
		}
		taskReview.TaskID = &id
		if err := validateSessionID(taskReview.SessionID); err != nil {
			return err
		}
		taskReview.Stdin = args[1] == "-"
		taskReview.Activity = args[1]
		if !taskReview.Stdin {
			if _, err := rpc.ParseTaskReview([]byte(args[1])); err != nil {
				return fmt.Errorf("invalid task review report")
			}
		}
		return nil
	}
	for _, spec := range []struct{ name, method, description string }{
		{"correction-add", "correction.add", "Record corrections for review findings"},
		{"correction-check", "correction.check", "Report a focused correction check"},
	} {
		op := &Operation{}
		cmd := command(spec.name, spec.method, spec.description, op)
		cmd.Use = spec.name + " <report>"
		cmd.Args = oneArgument
		cmd.Flags().StringVar(&op.SessionID, "session-id", "", "Session UUID")
		cmd.PreRunE = func(cmd *cobra.Command, args []string) error {
			if err := validateSessionID(op.SessionID); err != nil {
				return err
			}
			op.Stdin = args[0] == "-"
			op.Activity = args[0]
			if op.Stdin {
				return nil
			}
			return op.ValidateActivity([]byte(args[0]))
		}
	}
	open.Args = oneArgument
	open.PreRunE = func(cmd *cobra.Command, args []string) error {
		if err := validateSessionID(step.SessionID); err != nil {
			return err
		}
		if !rpc.ValidStepName(args[0]) {
			return fmt.Errorf("step name must be nonblank UTF-8")
		}
		step.Name = args[0]
		if cmd.Flags().Changed("testing-task") {
			id, err := positiveID(cmd.Flags().Lookup("testing-task").Value.String())
			if err != nil || cmd.Flags().Changed("task-id") || cmd.Flags().Changed("review-task") || cmd.Flags().Changed("delivery-task") || step.Actor != "tdd" {
				return fmt.Errorf("--testing-task requires a positive ID and --actor tdd without another task selector")
			}
			step.TestingTask = &id
		} else if cmd.Flags().Changed("review-task") {
			id, err := positiveID(cmd.Flags().Lookup("review-task").Value.String())
			if err != nil || cmd.Flags().Changed("task-id") || cmd.Flags().Changed("delivery-task") || !rpc.ValidReviewActor(step.Actor) {
				return fmt.Errorf("--review-task requires a positive ID and --actor tdd or review, without --task-id or --delivery-task")
			}
			step.ReviewTask = &id
		} else if cmd.Flags().Changed("delivery-task") {
			id, err := positiveID(cmd.Flags().Lookup("delivery-task").Value.String())
			if err != nil || cmd.Flags().Changed("task-id") || !rpc.ValidActor(step.Actor) {
				return fmt.Errorf("--delivery-task requires a positive ID and --actor, without --task-id")
			}
			step.DeliveryTask = &id
		} else if cmd.Flags().Changed("actor") {
			return fmt.Errorf("--actor requires --delivery-task, --review-task or --testing-task")
		}
		if cmd.Flags().Changed("task-id") {
			raw, _ := cmd.Flags().GetString("task-id")
			id, err := positiveID(raw)
			if err != nil {
				return fmt.Errorf("--task-id must be a positive decimal integer")
			}
			step.TaskID = &id
		}
		return nil
	}

	for _, view := range []string{"export", "preview", "show"} {
		op := &Operation{}
		description, defaultView := "Read the plan "+view, "latest"
		if view == "show" {
			description, defaultView = "Read the active plan scope", "active plan"
		}
		show := command("plan-"+view, "plan."+view, description, op)
		show.Flags().StringVar(&op.SessionID, "session-id", "", "Session UUID")
		show.Flags().String("revision", "", "Positive revision number (default "+defaultView+")")
		show.PreRunE = func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("revision") {
				raw, _ := cmd.Flags().GetString("revision")
				id, err := positiveID(raw)
				if err != nil {
					return fmt.Errorf("--revision must be a positive decimal integer")
				}
				op.Revision = &id
			}
			return validateSessionID(op.SessionID)
		}
	}
	draft := &Operation{}
	startDraft := command("plan-draft", "plan.draft", "Start a draft from the approved revision", draft)
	startDraft.Flags().StringVar(&draft.SessionID, "session-id", "", "Session UUID")
	startDraft.PreRunE = func(cmd *cobra.Command, args []string) error { return validateSessionID(draft.SessionID) }
	for _, action := range []string{"approve", "reject", "discard", "wait"} {
		op := &Operation{}
		description := "Approve the current plan revision"
		if action == "reject" {
			description = "Request changes to the current plan revision"
		}
		if action == "discard" {
			description = "Discard a draft and resume the approved revision"
		}
		if action == "wait" {
			description = "Wait for approval of one numbered revision"
		}
		decision := command("plan-"+action, "plan."+action, description, op)
		decision.Flags().StringVar(&op.SessionID, "session-id", "", "Session UUID")
		decision.Flags().String("revision", "", "Required positive revision number")
		if action == "wait" {
			decision.Flags().BoolVar(&op.Answers, "answers", false, "Wait for submitted answers instead of approval")
			decision.Long = "Wait for approval of the specified revision. Use --answers for a question round. With --json, success prints one approved or answered result. Answers require a separate plan revision for approval."
		}
		if action != "wait" {
			decision.Flags().StringVar(&op.Actor, "actor", "", "Actor name (default owner)")
		}
		if action == "reject" {
			decision.Flags().StringVar(&op.Reason, "reason", "", "Required requested changes")
		}
		decision.PreRunE = func(cmd *cobra.Command, args []string) error {
			id, err := positiveID(cmd.Flags().Lookup("revision").Value.String())
			if err != nil {
				return fmt.Errorf("--revision must be a positive decimal integer")
			}
			if cmd.Flags().Changed("actor") && !rpc.ValidActor(op.Actor) {
				return fmt.Errorf("--actor must be a nonblank name without controls")
			}
			if action == "reject" {
				if err := rpc.ValidateReason(op.Reason); err != nil {
					return fmt.Errorf("--%w", err)
				}
			}
			op.Revision = &id
			return validateSessionID(op.SessionID)
		}
	}
	planFile := func(name, method, description string) *cobra.Command {
		plan := &Operation{}
		cmd := command(name, method, description, plan)
		cmd.Use = name + " <file> | --stdin"
		cmd.Flags().BoolVar(&plan.Stdin, "stdin", false, "Read Markdown from standard input (up to 1 MiB)")
		cmd.Flags().StringVar(&plan.SessionID, "session-id", "", "Session UUID")
		cmd.Args = func(cmd *cobra.Command, args []string) error {
			if err := validateFlags(cmd); err != nil {
				return err
			}
			if plan.Stdin {
				return cobra.NoArgs(cmd, args)
			}
			if method == "plan.validate" {
				return cobra.MaximumNArgs(1)(cmd, args)
			}
			return oneArgument(cmd, args)
		}
		cmd.PreRunE = func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 && strings.TrimSpace(args[0]) == "" {
				return fmt.Errorf("plan file is required")
			}
			if len(args) == 1 {
				plan.PlanFile = args[0]
			}
			return validateSessionID(plan.SessionID)
		}
		return cmd
	}
	planFile("plan-import", "plan.import", "Import a Markdown plan. Question sections allow a preliminary revision before tasks")
	validate := planFile("plan-validate", "plan.validate", "Inspect a stored plan or Markdown candidate")
	validate.Use = "plan-validate [file | --stdin]"
	validate.Long = `Inspect the latest draft, even if rejected, or the current plan if no draft exists.
Supply a file or --stdin to check a Markdown candidate against the current session.
See the mapped criteria and required checks for each task and the session.

  wip plan-validate --session-id <id>
  wip plan-validate <file> --session-id <id>
  wip plan-validate --stdin --session-id <id>

Valid plans exit 0. The status is questions for a preliminary round, ready for approval or unresolved
when criteria need task IDs. Invalid plans and runtime failures exit 1.`
	closeStep := &Operation{}
	finish := command("step-finish", "step.finish", "Finish an open step", closeStep)
	finish.Long = "For repeat final testing use succeeded only after all required checks pass. Use failed, cancelled or interrupted to release the attempt for a retry."
	finish.Use = "step-finish <step_id>"
	finish.Flags().StringVar(&closeStep.SessionID, "session-id", "", "Session UUID")
	finish.Flags().StringVar(&closeStep.Outcome, "outcome", "", "Outcome (succeeded, failed, cancelled or interrupted)")
	finish.Args = oneArgument
	finish.PreRunE = func(cmd *cobra.Command, args []string) error {
		if err := validateSessionID(closeStep.SessionID); err != nil {
			return err
		}
		id, err := positiveID(args[0])
		if err != nil {
			return err
		}
		closeStep.StepID = id
		if !rpc.ValidOutcome(closeStep.Outcome) {
			return fmt.Errorf("--outcome must be succeeded, failed, cancelled or interrupted")
		}
		return nil
	}

	addNote := func(name, method, description string, op *Operation) *cobra.Command {
		cmd := command(name, method, description, op)
		cmd.Use = name + " <text>"
		cmd.Flags().StringVar(&op.SessionID, "session-id", "", "Session UUID")
		cmd.Flags().StringVar(&op.Actor, "actor", "", "Actor name (default agent)")
		cmd.Flags().String("task-id", "", "Task ID")
		cmd.Args = oneArgument
		cmd.PreRunE = func(cmd *cobra.Command, args []string) error {
			if err := validateSessionID(op.SessionID); err != nil {
				return err
			}
			if cmd.Flags().Changed("actor") && !rpc.ValidActor(op.Actor) {
				return fmt.Errorf("--actor must be a nonblank name without controls")
			}
			if cmd.Flags().Changed("task-id") {
				id, err := positiveID(cmd.Flags().Lookup("task-id").Value.String())
				if err != nil {
					return fmt.Errorf("--task-id must be a positive decimal integer")
				}
				op.TaskID = &id
			}
			if rpc.ValidateReason(args[0]) != nil {
				return fmt.Errorf("text must be nonblank UTF-8 without unsafe controls")
			}
			if cmd.Flags().Changed("reason") {
				if err := rpc.ValidateReason(op.Reason); err != nil {
					return err
				}
			}
			op.Text = args[0]
			return nil
		}
		return cmd
	}
	addNote("comment-add", "comment.add", "Append a comment to history", &Operation{})
	decision := &Operation{}
	addDecision := addNote("decision-add", "decision.add", "Append a decision to history", decision)
	addDecision.Flags().StringVar(&decision.Reason, "reason", "", "Optional rationale")
	listTasks := &Operation{}
	tasks := command("task-list", "task.list", "List tasks in plan order", listTasks)
	tasks.Flags().StringVar(&listTasks.SessionID, "session-id", "", "Session UUID")
	tasks.PreRunE = func(cmd *cobra.Command, args []string) error { return validateSessionID(listTasks.SessionID) }
	detail := &Operation{}
	showTask := command("task-show", "task.show", "Show task details and the latest handoff", detail)
	showTask.Use = "task-show <task_id>"
	showTask.Flags().StringVar(&detail.SessionID, "session-id", "", "Session UUID")
	showTask.Args = oneArgument
	showTask.PreRunE = func(cmd *cobra.Command, args []string) error {
		id, err := positiveID(args[0])
		if err != nil {
			return fmt.Errorf("task ID must be a positive decimal integer")
		}
		detail.TaskID = &id
		return validateSessionID(detail.SessionID)
	}
	history := &Operation{}
	historyCmd := command("session-history", "session.history", "Show workflow history", history)
	historyCmd.Use = "session-history [task_id]"
	historyCmd.Flags().BoolVar(&history.Commands, "commands", false, "Show recorded calls and totals")
	historyCmd.Flags().StringVar(&history.SessionID, "session-id", "", "Session UUID")
	historyCmd.Args = func(cmd *cobra.Command, args []string) error {
		if err := validateFlags(cmd); err != nil {
			return err
		}
		return cobra.MaximumNArgs(1)(cmd, args)
	}
	historyCmd.PreRunE = func(cmd *cobra.Command, args []string) error {
		if len(args) == 1 {
			id, err := positiveID(args[0])
			if err != nil {
				return fmt.Errorf("task ID must be a positive decimal integer")
			}
			history.TaskID = &id
		}
		return validateSessionID(history.SessionID)
	}
	checkpointCommands(command, oneArgument)
	checkBatchCommand(command, oneArgument)
	registerUsageAdd(command, oneArgument)
	registerUsageRead(command)
	compact := &Operation{}
	compactCmd := command("session-context", "session.context", "Show handoff context and outstanding checks", compact)
	compactCmd.Long = "Use --view verify for outstanding checks and ordinary named steps. For repeat final testing match testing_task.testing.attempt.step_id with the returned step ID before reporting."
	compactCmd.Flags().StringVar(&compact.SessionID, "session-id", "", "Session UUID")
	compactCmd.Flags().String("task-id", "", "Select a task without changing the recommendation")
	compactCmd.Flags().StringVar(&compact.View, "view", "", "Include task, verify, review or delivery details")
	compactCmd.PreRunE = func(cmd *cobra.Command, args []string) error {
		if cmd.Flags().Changed("view") && !rpc.ValidContextView(compact.View) {
			return fmt.Errorf("--view must be task, verify, review or delivery")
		}
		if cmd.Flags().Changed("task-id") {
			id, err := positiveID(cmd.Flags().Lookup("task-id").Value.String())
			if err != nil {
				return fmt.Errorf("--task-id must be a positive decimal integer")
			}
			compact.TaskID = &id
		}
		return validateSessionID(compact.SessionID)
	}
	next := &Operation{}
	nextCmd := command("session-next", "session.next", "Show the next action", next)
	nextCmd.Flags().StringVar(&next.SessionID, "session-id", "", "Session UUID")
	nextCmd.PreRunE = func(cmd *cobra.Command, args []string) error { return validateSessionID(next.SessionID) }
	verify := &Operation{}
	verifyCmd := command("session-verify", "session.verify", "Save an agent's session check report", verify)
	verifyCmd.Long = "For registered repeat final testing include the active testing_step_id, source_revision and source_digest in the report. Use reporter tdd and the approved revision. The returned step_id identifies the check itself."
	verifyCmd.Use = "session-verify <report>"
	verifyCmd.Args = oneArgument
	verifyCmd.Flags().StringVar(&verify.SessionID, "session-id", "", "Session UUID")
	verifyCmd.PreRunE = func(cmd *cobra.Command, args []string) error {
		if err := validateSessionID(verify.SessionID); err != nil {
			return err
		}
		if err := verify.readCheck(args[0]); err != nil {
			return err
		}
		if verify.Check.CriterionID != 0 {
			return fmt.Errorf("criterion_id requires task-check")
		}
		return nil
	}
	sessionChange := func(name, method, description string, op *Operation) *cobra.Command {
		cmd := command(name, method, description, op)
		cmd.Flags().StringVar(&op.SessionID, "session-id", "", "Session UUID")
		cmd.Flags().StringVar(&op.Actor, "actor", "", "Actor name (default agent)")
		cmd.PreRunE = func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("actor") && !rpc.ValidActor(op.Actor) {
				return fmt.Errorf("--actor must be a nonblank name without controls")
			}
			if cmd.Flags().Changed("reason") {
				if err := rpc.ValidateReason(op.Reason); err != nil {
					return err
				}
			}
			return validateSessionID(op.SessionID)
		}
		return cmd
	}
	pause := &Operation{}
	sessionChange("session-pause", "session.pause", "Pause a session", pause).Flags().StringVar(&pause.Reason, "reason", "", "Reason to pause")
	sessionChange("session-resume", "session.resume", "Resume a session", &Operation{})
	review := &Operation{}
	reviewCmd := command("session-review", "session.review", "Record a review decision", review)
	reviewCmd.Use = "session-review <report>"
	reviewCmd.Args = oneArgument
	reviewCmd.Flags().StringVar(&review.Delivery, "delivery", "", "Destination label for worktree delivery after a clean review")
	reviewCmd.Flags().StringVar(&review.SessionID, "session-id", "", "Session UUID")
	reviewCmd.PreRunE = func(cmd *cobra.Command, args []string) error {
		if cmd.Flags().Changed("delivery") && !rpc.ValidActor(review.Delivery) {
			return fmt.Errorf("--delivery requires a nonblank destination label")
		}
		if err := validateSessionID(review.SessionID); err != nil {
			return err
		}
		if args[0] == "-" {
			review.Stdin = true
			return nil
		}
		var err error
		review.Review, err = rpc.ParseReview([]byte(args[0]))
		if err != nil {
			return fmt.Errorf("invalid review report")
		}
		return nil
	}
	finishSession := &Operation{}
	finishCmd := command("session-finish", "session.finish", "Finish an approved session", finishSession)
	finishCmd.Flags().StringVar(&finishSession.SessionID, "session-id", "", "Session UUID")
	finishCmd.PreRunE = func(cmd *cobra.Command, args []string) error { return validateSessionID(finishSession.SessionID) }
	export := &Operation{}
	exportCmd := command("session-export", "session.export", "Export session progress, plan and review evidence", export)
	exportCmd.Flags().StringVar(&export.SessionID, "session-id", "", "Session UUID")
	exportCmd.PreRunE = func(cmd *cobra.Command, args []string) error { return validateSessionID(export.SessionID) }
	stats := &Operation{}
	statsCmd := command("session-stats", "session.stats", "Show session time and activity statistics", stats)
	statsCmd.Flags().StringVar(&stats.SessionID, "session-id", "", "Session UUID")
	statsCmd.Flags().String("page", "", "Positive detail page number (default 1)")
	statsCmd.Flags().String("stage", "", "Filter details by stage")
	statsCmd.Long = "Show session time and activity statistics. Page through events with --page and filter details with --stage. Stage keys are " + strings.Join(rpc.StatsStages[:], ", ") + "."
	statsCmd.PreRunE = func(cmd *cobra.Command, args []string) error {
		if err := validateSessionID(stats.SessionID); err != nil {
			return err
		}
		if cmd.Flags().Changed("page") {
			page, err := positiveID(cmd.Flags().Lookup("page").Value.String())
			if err != nil {
				return fmt.Errorf("page must be a positive decimal integer")
			}
			stats.Stats.Page = page
		}
		if cmd.Flags().Changed("stage") {
			stage := cmd.Flags().Lookup("stage").Value.String()
			if !slices.Contains(rpc.StatsStages[:], stage) {
				return fmt.Errorf("unknown statistics stage")
			}
			stats.Stats.Stage = stage
		}
		return nil
	}
	status := &Operation{}
	show := command("session-status", "session.status", "Show session status", status)
	show.Flags().StringVar(&status.SessionID, "session-id", "", "Session UUID")
	show.PreRunE = func(cmd *cobra.Command, args []string) error {
		return validateSessionID(status.SessionID)
	}

	// Cobra can include rejected arguments in errors. Keep password command
	// diagnostics independent of the supplied values, including leading flags.
	redact := false
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") || arg == "help" {
			continue
		}
		if strings.HasPrefix(arg, "password-") {
			redact = true
			break
		}
		if cmd, _, err := root.Find([]string{arg}); err == nil && cmd != root {
			break
		}
	}
	// Validate the command before Cobra registers its internal completion endpoints.
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		root.InitDefaultHelpCmd()
		if _, _, err := root.Find(args[:1]); err != nil {
			if redact {
				fmt.Fprintln(diagnostics, "wip: invalid password command. Run wip --help for usage.")
				return 2
			}
			fmt.Fprintf(diagnostics, "wip: %s\nRun wip --help for usage.\n", TerminalText(err.Error()))
			return 2
		}
	}
	// Cobra searches past flags for a command. Keep operation flags after its name.
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			break
		}
		if arg != "--help" && arg != "-h" {
			if redact {
				fmt.Fprintln(diagnostics, "wip: invalid password command. Run wip --help for usage.")
				return 2
			}
			fmt.Fprintf(diagnostics, "wip: unknown flag %q\nRun wip --help for usage.\n", arg)
			return 2
		}
	}
	cmd, err := root.ExecuteC()
	if err == nil {
		err = helpErr
	}
	if err == nil {
		return 0
	}
	if cmd == nil || cmd.Name() == "help" {
		cmd = root
	}
	if code == 2 && report != nil && cmd != root {
		op := rejectedOperation(cmd, args)
		if op.SessionID != "" {
			report(op)
		}
	}
	if redact && code == 2 {
		err = fmt.Errorf("invalid password command arguments")
	}
	fmt.Fprintf(diagnostics, "%s: %s\n", cmd.CommandPath(), TerminalText(err.Error()))
	if code == 2 {
		fmt.Fprintf(diagnostics, "Run %s --help for usage.\n", cmd.CommandPath())
	}
	return code
}

func validateSessionID(id string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("--session-id is required and cannot be blank")
	}
	if _, err := uuid.Parse(id); err != nil {
		return fmt.Errorf("--session-id must be a UUID")
	}
	return nil
}

func (op *Operation) ValidateActivity(raw []byte) error {
	var err error
	switch op.Command {
	case "task-review":
		_, err = rpc.ParseTaskReview(raw)
	case "correction-add":
		_, err = rpc.ParseCorrectionBatch(raw)
	case "correction-check":
		_, err = rpc.ParseCorrectionCheck(raw)
	}
	if err != nil {
		if op.Command == "task-review" {
			return fmt.Errorf("invalid task review report")
		}
		return fmt.Errorf("invalid %s report", op.Command)
	}
	return nil
}

func (op *Operation) readCheck(value string) error {
	if value == "-" {
		op.Stdin = true
		return nil
	}
	report, err := rpc.ParseCheck([]byte(value))
	if err != nil {
		return fmt.Errorf("invalid check report")
	}
	op.Check = report
	return nil
}

func positiveID(value string) (int64, error) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 || strings.HasPrefix(value, "+") {
		return 0, fmt.Errorf("step ID must be a positive decimal integer")
	}
	return id, nil
}

// TerminalText escapes control and formatting characters in untrusted terminal output.
func TerminalText(s string) string {
	var text strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			quoted := strconv.QuoteRune(r)
			text.WriteString(quoted[1 : len(quoted)-1])
		} else {
			text.WriteRune(r)
		}
	}
	return text.String()
}
