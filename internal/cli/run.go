package cli

import (
	"fmt"
	"io"
	"strings"
	"uuid"

	"github.com/spf13/cobra"
)

// Operation carries validated CLI inputs. Local startup has an empty Method.
type Operation struct {
	Command     string
	Method      string
	JSON        bool
	ProjectID   string
	Issue       string
	Branch      string
	WorkingTree string
	SessionID   string
}

const usage = `Usage:
  {{.CommandPath}}{{if .HasAvailableSubCommands}} <command>{{end}} [flags]
{{if .HasAvailableSubCommands}}
Available Commands:{{range .Commands}}{{if .IsAvailableCommand}}
  {{rpad .Name .NamePadding}} {{.Short}}{{end}}{{end}}

Use "wip <command> --help" for command details.
{{end}}
Flags:
{{.LocalFlags.FlagUsages}}`

// Run handles one invocation and returns its process exit code.
func Run(args []string, out, diagnostics io.Writer, execute func(Operation) error) int {
	root := &cobra.Command{
		Use:           "wip",
		Short:         "Track agent work. Project and session discovery commands are pending in this build.",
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
		for i := 1; i < len(args); i++ {
			if strings.HasPrefix(args[i], "-test.") {
				return fmt.Errorf("unknown flag %q", args[i])
			}
			if flag := cmd.Flags().Lookup(strings.TrimPrefix(args[i], "--")); flag != nil && flag.NoOptDefVal == "" {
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
		if name == "project-list" || name == "session-list" {
			cmd.Long += " Command execution is pending in this build."
		}
		cmd.Flags().BoolVar(&op.JSON, "json", false, "Print JSON output")
		root.AddCommand(cmd)
		return cmd
	}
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

	status := &Operation{}
	show := command("session-status", "session.status", "Show session status", status)
	show.Flags().StringVar(&status.SessionID, "session-id", "", "Session UUID")
	show.PreRunE = func(cmd *cobra.Command, args []string) error {
		if strings.TrimSpace(status.SessionID) == "" {
			return fmt.Errorf("--session-id is required and cannot be blank")
		}
		if _, err := uuid.Parse(status.SessionID); err != nil {
			return fmt.Errorf("--session-id must be a UUID")
		}
		return nil
	}

	// Validate the command before Cobra registers its internal completion endpoints.
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		root.InitDefaultHelpCmd()
		if _, _, err := root.Find(args[:1]); err != nil {
			fmt.Fprintf(diagnostics, "wip: %v\nRun wip --help for usage.\n", err)
			return 2
		}
	}
	// Cobra searches past flags for a command. Keep operation flags after its name.
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			break
		}
		if arg != "--help" && arg != "-h" {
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
	fmt.Fprintf(diagnostics, "%s: %v\n", cmd.CommandPath(), err)
	if code == 2 {
		fmt.Fprintf(diagnostics, "Run %s --help for usage.\n", cmd.CommandPath())
	}
	return code
}
