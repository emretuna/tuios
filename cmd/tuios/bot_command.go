package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Gaurav-Gosain/tuios/internal/bots"
	"github.com/Gaurav-Gosain/tuios/internal/config"
	"github.com/Gaurav-Gosain/tuios/internal/errfmt"
	"github.com/Gaurav-Gosain/tuios/internal/jsonx"
	"github.com/spf13/cobra"
)

type botRowJSON struct {
	Manifest   bots.BotManifest `json:"manifest"`
	Dir        string           `json:"dir"`
	SoulPath   string           `json:"soul_path"`
	MemoryPath string           `json:"memory_path"`
	State      bots.BotState    `json:"state"`
	Running    int              `json:"running"`
	NextRunAt  int64            `json:"next_run_at"`
}

type botListResult struct {
	Bots  []botRowJSON `json:"bots"`
	Total int          `json:"total"`
}

type botOneResult struct {
	Bot    botRowJSON `json:"bot"`
	Soul   string     `json:"soul"`
	Memory string     `json:"memory"`
}

type botRunsResult struct {
	Runs  []bots.RunRecord `json:"runs"`
	Total int              `json:"total"`
}

type botRunResult struct {
	RunID    string `json:"run_id"`
	BotID    string `json:"bot_id"`
	Session  string `json:"session"`
	WindowID string `json:"window_id"`
	Status   string `json:"status"`
}

func botStatusText(row botRowJSON) string {
	if row.State.AutoPaused {
		return "paused"
	}
	if !row.Manifest.Enabled {
		return "disabled"
	}
	if row.Running > 0 {
		return fmt.Sprintf("running (%d)", row.Running)
	}
	return "idle"
}

func botNextText(nextRunAt int64) string {
	if nextRunAt <= 0 {
		return "-"
	}
	return time.Unix(0, nextRunAt).Format("2006-01-02 15:04")
}

func newBotCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "bot",
		Aliases: []string{"bots"},
		Short:   "Manage scheduled agent bots",
		Long: `A bot is a stored agent definition with a task, a soul and a memory,
plus triggers that start it: manually, on an interval, on a cron
schedule, once, or when an event happens. Bots live in
<configDir>/bots/<id>/ as bot.toml, SOUL.md and MEMORY.md. See docs/BOTS.md.`,
	}
	cmd.AddCommand(
		newBotTemplatesCommand(),
		newBotNewCommand(),
		newBotLsCommand(),
		newBotInfoCommand(),
		newBotRunCommand(),
		newBotStopCommand(),
		newBotEnableCommand(),
		newBotDisableCommand(),
		newBotEditCommand(),
		newBotLogsCommand(),
		newBotRmCommand(),
	)
	return cmd
}

func newBotTemplatesCommand() *cobra.Command {
	var jsonOutput bool
	var category string
	cmd := &cobra.Command{
		Use:   "templates",
		Short: "List the built-in bot templates",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			params := map[string]any{}
			if category != "" {
				params["category"] = category
			}
			return botVerbPrint("list-bot-templates", params, jsonOutput, func(raw json.RawMessage) error {
				var res struct {
					Templates []bots.Template `json:"templates"`
					Total     int             `json:"total"`
				}
				if err := jsonx.Unmarshal(raw, &res); err != nil {
					return err
				}
				for _, tpl := range res.Templates {
					fmt.Printf("%s · %s · %s\n", tpl.ID, tpl.Category, tpl.Name)
					if len(tpl.Args) > 0 {
						names := make([]string, 0, len(tpl.Args))
						for _, a := range tpl.Args {
							names = append(names, a.Name)
						}
						fmt.Printf("  args: %s\n", strings.Join(names, ", "))
					}
				}
				return nil
			})
		},
	}
	cmd.Flags().StringVar(&category, "category", "", "Only templates in this category")
	addJSONFlag(cmd, &jsonOutput)
	return cmd
}

func botVerbPrint(verb string, params any, jsonOutput bool, text func(json.RawMessage) error) error {
	raw, err := localVerb(verb, params, 0, jsonOutput)
	if err != nil {
		return err
	}
	if jsonOutput {
		return printVerbResult(raw, true)
	}
	return text(raw)
}

type botNewOptions struct {
	ID             string
	Template       string
	Runtime        string
	Agent          string
	Preset         string
	Model          string
	Effort         string
	PermissionMode string
	Cwd            string
	Session        string
	Isolation      string
	BaseBranch     string
	Schedule       string
	Cron           string
	Every          string
	At             string
	Timeout        string
	Grants         []string
	Args           []string
	Disabled       bool
}

func botNewParams(opts botNewOptions) (map[string]any, error) {
	schedules := []struct{ flag, value, prefix string }{
		{"--schedule", opts.Schedule, ""},
		{"--cron", opts.Cron, "cron:"},
		{"--every", opts.Every, "every:"},
		{"--at", opts.At, "once:"},
	}
	var chosen []string
	schedule := ""
	for _, s := range schedules {
		if s.value != "" {
			chosen = append(chosen, s.flag)
			schedule = s.prefix + s.value
		}
	}
	if len(chosen) > 1 {
		return nil, errfmt.Errorf("only one of --schedule, --cron, --every and --at may be given, got %s", strings.Join(chosen, ", "))
	}
	params := map[string]any{"id": opts.ID}
	set := func(key, value string) {
		if value != "" {
			params[key] = value
		}
	}
	set("template", opts.Template)
	set("runtime_mode", opts.Runtime)
	set("agent", opts.Agent)
	set("preset", opts.Preset)
	set("model", opts.Model)
	set("effort", opts.Effort)
	set("permission_mode", opts.PermissionMode)
	set("cwd", opts.Cwd)
	set("session", opts.Session)
	set("isolation", opts.Isolation)
	set("base_branch", opts.BaseBranch)
	set("schedule", schedule)
	set("timeout", opts.Timeout)
	if len(opts.Grants) > 0 {
		params["grants"] = opts.Grants
	}
	if opts.Disabled {
		params["enabled"] = false
	}
	if len(opts.Args) > 0 {
		args := map[string]string{}
		for _, kv := range opts.Args {
			k, v, ok := strings.Cut(kv, "=")
			if !ok || k == "" {
				return nil, errfmt.Errorf("invalid --arg %q: use key=value", kv)
			}
			args[k] = v
		}
		params["args"] = args
	}
	return params, nil
}

func newBotNewCommand() *cobra.Command {
	var jsonOutput bool
	var opts botNewOptions
	cmd := &cobra.Command{
		Use:   "new <id>",
		Short: "Create a bot, from a template or from flags",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			opts.ID = args[0]
			params, err := botNewParams(opts)
			if err != nil {
				return err
			}
			return botVerbPrint("create-bot", params, jsonOutput, func(raw json.RawMessage) error {
				var res struct {
					Bot botRowJSON `json:"bot"`
				}
				if err := jsonx.Unmarshal(raw, &res); err != nil {
					return err
				}
				fmt.Printf("Created bot %s at %s\n", res.Bot.Manifest.ID, res.Bot.Dir)
				return nil
			})
		},
	}
	f := cmd.Flags()
	f.StringVar(&opts.Template, "template", "", "Built-in template id (see bot templates)")
	f.StringVar(&opts.Runtime, "runtime", "tui", "Runtime mode: tui, acp or codex")
	f.StringVar(&opts.Agent, "agent", "", "Harness or program to start")
	f.StringVar(&opts.Preset, "preset", "", "Named [agents.presets] entry")
	f.StringVar(&opts.Model, "model", "", "Model to ask the harness for")
	f.StringVar(&opts.Effort, "effort", "", "Reasoning effort to ask the harness for")
	f.StringVar(&opts.PermissionMode, "permission-mode", "", "Permission mode to start the harness in")
	f.StringVar(&opts.Cwd, "cwd", "", "Folder the bot's agent starts in")
	f.StringVar(&opts.Session, "session", "", "Session the bot's pane opens in (default: bots)")
	f.StringVar(&opts.Isolation, "isolation", "", "Isolation: shared or worktree")
	f.StringVar(&opts.BaseBranch, "base-branch", "", "Branch a worktree run branches from")
	f.StringVar(&opts.Schedule, "schedule", "", "Schedule: manual, every:<duration>, cron:<expr> or once:<timestamp>")
	f.StringVar(&opts.Cron, "cron", "", "Cron expression (sugar for cron:<expr>)")
	f.StringVar(&opts.Every, "every", "", "Interval duration (sugar for every:<duration>)")
	f.StringVar(&opts.At, "at", "", "One-shot timestamp (sugar for once:<timestamp>)")
	f.StringVar(&opts.Timeout, "timeout", "", "How long one run may take, as a Go duration")
	f.StringArrayVar(&opts.Grants, "grant", nil, "Grant for the bot's pane; repeatable. respond and admin are refused")
	f.StringArrayVar(&opts.Args, "arg", nil, "Template argument key=value; repeatable")
	f.BoolVar(&opts.Disabled, "disabled", false, "Create the bot disabled")
	addJSONFlag(cmd, &jsonOutput)
	return cmd
}

func newBotLsCommand() *cobra.Command {
	var jsonOutput bool
	cmd := &cobra.Command{
		Use:     "ls",
		Aliases: []string{"list"},
		Short:   "List bots",
		Args:    cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return botVerbPrint("list-bots", map[string]any{}, jsonOutput, func(raw json.RawMessage) error {
				var res botListResult
				if err := jsonx.Unmarshal(raw, &res); err != nil {
					return err
				}
				fmt.Printf("%-16s %-24s %-8s %-28s %-14s %s\n", "ID", "NAME", "RUNTIME", "SCHEDULE", "STATUS", "NEXT")
				for _, row := range res.Bots {
					fmt.Printf("%-16s %-24s %-8s %-28s %-14s %s\n",
						row.Manifest.ID, row.Manifest.Name, row.Manifest.RuntimeMode,
						bots.FormatTriggers(row.Manifest.Triggers), botStatusText(row), botNextText(row.NextRunAt))
				}
				return nil
			})
		},
	}
	addJSONFlag(cmd, &jsonOutput)
	return cmd
}

func newBotInfoCommand() *cobra.Command {
	var jsonOutput bool
	cmd := &cobra.Command{
		Use:   "info <id>",
		Short: "Show one bot and its last runs",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return botVerbPrint("get-bot", map[string]any{"id": args[0]}, jsonOutput, func(raw json.RawMessage) error {
				var res botOneResult
				if err := jsonx.Unmarshal(raw, &res); err != nil {
					return err
				}
				man := res.Bot.Manifest
				fmt.Printf("ID:          %s\n", man.ID)
				fmt.Printf("Name:        %s\n", man.Name)
				if man.Description != "" {
					fmt.Printf("Description: %s\n", man.Description)
				}
				if man.Template != "" {
					fmt.Printf("Template:    %s\n", man.Template)
				}
				fmt.Printf("Runtime:     %s\n", man.RuntimeMode)
				fmt.Printf("Agent:       %s\n", man.Agent)
				if man.Preset != "" {
					fmt.Printf("Preset:      %s\n", man.Preset)
				}
				fmt.Printf("Enabled:     %t\n", man.Enabled)
				fmt.Printf("Schedule:    %s\n", bots.FormatTriggers(man.Triggers))
				fmt.Printf("Status:      %s\n", botStatusText(res.Bot))
				fmt.Printf("Next run:    %s\n", botNextText(res.Bot.NextRunAt))
				fmt.Printf("SOUL.md:     %s\n", res.Bot.SoulPath)
				fmt.Printf("MEMORY.md:   %s\n", res.Bot.MemoryPath)
				fmt.Printf("Directory:   %s\n", res.Bot.Dir)
				var runsRes botRunsResult
				if err := localVerbInto("list-bot-runs", map[string]any{"id": args[0], "limit": 5}, 0, false, &runsRes); err != nil {
					return err
				}
				if len(runsRes.Runs) > 0 {
					fmt.Println("\nRecent runs:")
					for _, r := range runsRes.Runs {
						printBotRunLine(r)
					}
				}
				return nil
			})
		},
	}
	addJSONFlag(cmd, &jsonOutput)
	return cmd
}

func printBotRunLine(r bots.RunRecord) {
	detail := r.Summary
	if r.Error != "" {
		detail = r.Error
	}
	fmt.Printf("%s · %s · %s · %s/%s · %s\n",
		time.Unix(0, r.StartedAt).Format("2006-01-02 15:04:05"), r.Status, r.Trigger, r.Session, r.WindowID, detail)
}

func newBotRunCommand() *cobra.Command {
	var jsonOutput, wait bool
	var prompt, cwd string
	var waitTimeout time.Duration
	cmd := &cobra.Command{
		Use:   "run <id>",
		Short: "Start one run of a bot now",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			params := map[string]any{"id": args[0]}
			if prompt != "" {
				params["prompt"] = prompt
			}
			if cwd != "" {
				params["cwd"] = cwd
			}
			raw, err := localVerb("run-bot", params, 0, jsonOutput)
			if err != nil {
				return err
			}
			var res botRunResult
			if err := jsonx.Unmarshal(raw, &res); err != nil {
				return err
			}
			if wait && res.Status == "running" {
				rec, werr := waitForBotRun(args[0], res.RunID, waitTimeout)
				if jsonOutput {
					if werr != nil {
						return werr
					}
					if rec != nil {
						rawRec, merr := jsonx.Marshal(rec)
						if merr != nil {
							return merr
						}
						return printVerbResult(rawRec, true)
					}
					return printVerbResult(raw, true)
				}
				if rec != nil {
					printBotRunLine(*rec)
				}
				if werr != nil {
					return werr
				}
				return nil
			}
			if jsonOutput {
				return printVerbResult(raw, true)
			}
			fmt.Printf("%s %s\n", res.Status, res.RunID)
			if res.WindowID != "" {
				fmt.Printf("Session %s window %s\n", res.Session, res.WindowID)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&prompt, "prompt", "", "Replace the bot's task for this run")
	cmd.Flags().StringVar(&cwd, "cwd", "", "Start this run in this folder")
	cmd.Flags().BoolVar(&wait, "wait", false, "Wait until the run finishes")
	cmd.Flags().DurationVar(&waitTimeout, "wait-timeout", 5*time.Minute, "How long --wait waits")
	addJSONFlag(cmd, &jsonOutput)
	return cmd
}

func waitForBotRun(botID, runID string, timeout time.Duration) (*bots.RunRecord, error) {
	deadline := time.Now().Add(timeout)
	for {
		var res botRunsResult
		if err := localVerbInto("list-bot-runs", map[string]any{"id": botID, "limit": 50}, 0, false, &res); err != nil {
			return nil, err
		}
		for i := range res.Runs {
			if res.Runs[i].RunID == runID {
				switch res.Runs[i].Status {
				case bots.RunStatusDone, bots.RunStatusErrored, bots.RunStatusStopped, bots.RunStatusTimeout:
					return &res.Runs[i], nil
				}
			}
		}
		if time.Now().After(deadline) {
			return nil, errfmt.Errorf("timed out after %s waiting for run %s", timeout, runID)
		}
		time.Sleep(time.Second)
	}
}

func newBotStopCommand() *cobra.Command {
	var jsonOutput bool
	var runID string
	cmd := &cobra.Command{
		Use:   "stop <id>",
		Short: "Stop a bot's active run",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			params := map[string]any{"id": args[0]}
			if runID != "" {
				params["run_id"] = runID
			}
			return botVerbPrint("stop-bot-run", params, jsonOutput, func(raw json.RawMessage) error {
				var res struct {
					BotID   string `json:"bot_id"`
					RunID   string `json:"run_id"`
					Stopped bool   `json:"stopped"`
				}
				if err := jsonx.Unmarshal(raw, &res); err != nil {
					return err
				}
				fmt.Printf("Stopped run %s of bot %s\n", res.RunID, res.BotID)
				return nil
			})
		},
	}
	cmd.Flags().StringVar(&runID, "run", "", "The run id to stop (default: the latest active run)")
	addJSONFlag(cmd, &jsonOutput)
	return cmd
}

func newBotToggleCommand(use, short, verb string) *cobra.Command {
	var jsonOutput bool
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return botVerbPrint(verb, map[string]any{"id": args[0]}, jsonOutput, func(raw json.RawMessage) error {
				var res struct {
					Bot botRowJSON `json:"bot"`
				}
				if err := jsonx.Unmarshal(raw, &res); err != nil {
					return err
				}
				fmt.Printf("Bot %s %s\n", res.Bot.Manifest.ID, verb[:len(verb)-4])
				return nil
			})
		},
	}
	addJSONFlag(cmd, &jsonOutput)
	return cmd
}

func newBotEnableCommand() *cobra.Command {
	return newBotToggleCommand("enable <id>", "Enable a bot and clear its auto-pause", "enable-bot")
}

func newBotDisableCommand() *cobra.Command {
	return newBotToggleCommand("disable <id>", "Disable a bot", "disable-bot")
}

func botDirFor(id string) (string, error) {
	configPath, err := config.GetConfigPath()
	if err != nil {
		return "", errfmt.Errorf("could not determine config path: %w", err)
	}
	return filepath.Join(bots.ConfigBotsDir(configPath), id), nil
}

func newBotEditCommand() *cobra.Command {
	var soul, memory bool
	cmd := &cobra.Command{
		Use:   "edit <id>",
		Short: "Open a bot's bot.toml, SOUL.md or MEMORY.md in your editor",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if soul && memory {
				return errfmt.Errorf("only one of --soul and --memory may be given")
			}
			dir, err := botDirFor(args[0])
			if err != nil {
				return err
			}
			name := "bot.toml"
			if soul {
				name = "SOUL.md"
			}
			if memory {
				name = "MEMORY.md"
			}
			path := filepath.Join(dir, name)
			if _, err := os.Stat(path); os.IsNotExist(err) {
				return errfmt.Errorf("no bot %s: %s does not exist (create it with tuios bot new)", args[0], path)
			}
			return openInEditor(path)
		},
	}
	cmd.Flags().BoolVar(&soul, "soul", false, "Edit SOUL.md instead of bot.toml")
	cmd.Flags().BoolVar(&memory, "memory", false, "Edit MEMORY.md instead of bot.toml")
	return cmd
}

func newBotLogsCommand() *cobra.Command {
	var jsonOutput bool
	var limit int
	cmd := &cobra.Command{
		Use:   "logs <id>",
		Short: "Show a bot's recent runs",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return botVerbPrint("list-bot-runs", map[string]any{"id": args[0], "limit": limit}, jsonOutput, func(raw json.RawMessage) error {
				var res botRunsResult
				if err := jsonx.Unmarshal(raw, &res); err != nil {
					return err
				}
				for _, r := range res.Runs {
					printBotRunLine(r)
				}
				return nil
			})
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 20, "The most runs to show")
	addJSONFlag(cmd, &jsonOutput)
	return cmd
}

func newBotRmCommand() *cobra.Command {
	var jsonOutput, yes bool
	cmd := &cobra.Command{
		Use:   "rm <id>",
		Short: "Delete a bot and its state",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if !yes {
				dir, err := botDirFor(args[0])
				if err != nil {
					return err
				}
				fmt.Printf("Delete bot %s at %s? [y/N] ", args[0], dir)
				line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
				if strings.TrimSpace(strings.ToLower(line)) != "y" {
					fmt.Println("Aborted.")
					return nil
				}
			}
			return botVerbPrint("delete-bot", map[string]any{"id": args[0]}, jsonOutput, func(raw json.RawMessage) error {
				fmt.Printf("Deleted bot %s\n", args[0])
				return nil
			})
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "Delete without asking")
	addJSONFlag(cmd, &jsonOutput)
	return cmd
}
