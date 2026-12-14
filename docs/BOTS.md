# Bots

A bot is a stored agent definition: a manifest, a soul and a memory, plus
triggers that start it. The daemon runs the bot in its own pane and records
what happened. Manage bots with `tuios bot …`, from the Bots overlay
(`ctrl+b B`, or command palette: **Bots: open**), or by editing their files — the daemon
re-reads them, so hand edits apply within a second.

## Where bots live

Definitions, in the folder beside your `config.toml`:

```
<configDir>/bots/<id>/
  bot.toml    the manifest
  SOUL.md     who the bot is and how it works
  MEMORY.md   what the bot remembers between runs
```

Run history and scheduler state, in the XDG state folder:

```
$XDG_STATE_HOME/tuios/bots/<id>/
  runs.jsonl  one JSON run record per line, newest kept last (200 kept)
  state.json  last run, next run, consecutive failures, auto-pause
```

(`<configDir>` is the folder of the config file the daemon loaded;
`$XDG_STATE_HOME` falls back to `~/.local/state`.)

## The prompt a run gets

Each run starts one agent pane with this prompt, built fresh from the
files at run start:

```
<SOUL.md>

---

<MEMORY.md>

---

<task>

---
Run context: bot <id> run <run-id> triggered by <trigger> at <time>.
```

The pane's environment carries `TUIOS_BOT_ID` and `TUIOS_BOT_RUN_ID`.
A run finishes when the agent stops working after having worked, or if
its pane closes; `errored` finishes it as failed. A run that outlives
its `timeout` finishes as `timeout`. After three consecutive failures
(or `max_consecutive_failures`) the bot auto-pauses: scheduled and event
runs stop, and a manual run or `enable-bot` clears the pause.

## bot.toml fields

| Field | Meaning |
|---|---|
| `id` | Bot id: lowercase letters, digits, `-` and `_`. Must match its folder. |
| `name` | Display name. Defaults to the id. |
| `description` | One line on what the bot does. |
| `template` | The template it was created from, if any. |
| `enabled` | Whether scheduled and event triggers may fire. Manual runs ignore it. |
| `runtime_mode` | `tui` (default), `acp` or `codex`: how the agent pane runs. |
| `agent` | The harness or program to start. Default `claude`. |
| `preset` | A named `[agents.presets]` entry; used when `agent` is empty. |
| `model`, `effort`, `permission_mode` | Passed to the harness when it takes them. |
| `args` | Extra arguments for the harness. |
| `env` | Extra environment for the pane. |
| `grants` | Grants the bot's pane holds. `respond` and `admin` are refused. |
| `cwd` | Folder the agent starts in. |
| `session` | Session the pane opens in. Default `bots`. |
| `isolation` | `shared` (default) or `worktree`. A worktree run prepares a git worktree at `bot/<id>/<run>` and starts there; tuios never removes it — the run record names its path. A folder that is not a repository falls back to shared. |
| `base_branch` | Branch a worktree run branches from. |
| `overlap` | `skip` (default), `queue` or `allow`: what a trigger does while the bot is at `max_concurrent`. |
| `max_concurrent` | Most runs of this bot in flight. Default 1. |
| `quiet_hours` | `HH:MM-HH:MM` in local time, such as `22:00-07:00` (wrapping past midnight is fine; equal ends mean all day). Scheduled and event runs are skipped inside it; manual runs are not. |
| `timeout` | How long one run may take. Default `30m`. |
| `keep_pane` | `on_error` (default), `always` or `never`: whether the pane stays after a run. |
| `max_consecutive_failures` | Failures in a row before auto-pause. Default 3. |
| `task` | The task text given to the agent on every run. |
| `template_args` | The template arguments the bot was created with. |
| `trigger` | One or more `[[trigger]]` tables, below. |

```toml
id = "pr-bot"
name = "PR reviewer"
enabled = true
runtime_mode = "tui"
agent = "claude"
task = "Review changes against main. Report critical issues first."

[[trigger]]
kind = "cron"
expr = "0 9 * * 1-5"
tz = "Europe/Berlin"

[[trigger]]
kind = "event"
on = ["agent-state"]
filter = "needs-input"
```

## Triggers

| `kind` | Fields | Meaning |
|---|---|---|
| `manual` | — | Only `tuios bot run` / `run-bot` starts it. |
| `interval` | `every` (duration, at least 10s) | Fires `every` after the last run finished. |
| `cron` | `expr` (5 fields or `@hourly`/`@daily`/`@weekly`/`@monthly`), optional `tz` | Fires on the cron schedule. |
| `once` | `at` (RFC 3339 or `YYYY-MM-DD HH:MM`) | Fires once, at that time. |
| `event` | `on` (event type names such as `agent-state`, `window-created`), optional `filter` (substring matched against session, window, title and body) | Fires when such an event happens. |

The `[bots]` table in `config.toml` sets daemon-wide limits:
`enabled` (default true), `max_concurrent` (default 3, across all
bots) and `quiet_hours` (same format as per-bot). See
[CONFIGURATION.md](CONFIGURATION.md#the-bots-table).

## Templates

`tuios bot templates` lists six built-in templates — coding: `bug-investigator`, `ci-triage`, `pr-review`; planning: `daily-standup`, `repo-hygiene`; releases: `release-notes`. A template is a folder with `template.toml`,
`SOUL.md` and `MEMORY.md`:

```toml
id = "pr-review"
category = "coding"
name = "PR Reviewer"
default_runtime_mode = "tui"
default_agent = "claude"
default_trigger = "manual"
default_task = "Review changes against {{.base_branch}}."

[[arg]]
name = "base_branch"
label = "Base branch"
type = "string"
default = "main"
```

Arg types are `string`, `enum` (with `options`), `path`, `bool` and
`schedule`. `{{.name}}` placeholders in the task, soul and memory are
filled from the args at `tuios bot new --template … --arg name=value`
time. The bots overlay's create wizard fills the same form; choosing a
template there materialises its arg rows.

## The Inbox

A bot run's questions, approvals and finished turns appear in the Inbox
like any agent's, badged `[bot:<id>]`. Set the Inbox filter to
`bot:<id>` to show only that bot's items.

## Verbs, grants and plugin hooks

| Verb | Grant (pane/plugin callers) | Effect |
|---|---|---|
| `list-bots`, `get-bot`, `list-bot-templates`, `list-bot-runs` | read | Read definitions, templates and run history. |
| `run-bot`, `stop-bot-run` | fan | Start or stop a run. |
| `create-bot`, `update-bot`, `delete-bot`, `enable-bot`, `disable-bot` | admin | Change definitions. |

A caller outside every pane (the CLI, the TUI) is the person and passes
these checks. A bot's own pane starts with its manifest `grants`;
`respond` and `admin` can never be given to a bot.

Stream events: `bot-run` (with `bot_id`, `bot_run_id`, `bot_status` of
`running`, `done`, `errored`, `stopped`, `timeout` or `paused`) and
`bot-changed` (`created`, `updated`, `deleted`, `enabled`, `disabled`).
Herdr plugins can subscribe to the hook names `bot.run_started`,
`bot.run_finished`, `bot.run_failed` and `bot.paused`.

Shell hooks (`[hooks]`) for bot runs: `bot-run-started`,
`bot-run-finished`, `bot-run-failed` and `bot-paused`, with
`TUIOS_BOT_ID`, `TUIOS_BOT_RUN_ID`, `TUIOS_BOT_OUTCOME` and
`TUIOS_BOT_REPO` in the environment. See [HOOKS.md](HOOKS.md).

## CLI

```
tuios bot templates [--category <category>] [--json]
tuios bot new <id> [--template <id>] [--runtime <mode>] [--agent <cli>] [--preset <name>] [--model <model>] [--effort <effort>] [--permission-mode <mode>] [--cwd <dir>] [--session <session>] [--isolation <mode>] [--base-branch <branch>] [--schedule <spec> | --cron <expr> | --every <duration> | --at <timestamp>] [--timeout <duration>] [--grant <grant>] [--arg <key=value>] [--disabled] [--json]
tuios bot ls [--json]
tuios bot info <id> [--json]
tuios bot run <id> [--prompt <text>] [--cwd <dir>] [--wait] [--wait-timeout <duration>] [--json]
tuios bot stop <id> [--run <run-id>] [--json]
tuios bot enable <id> [--json]
tuios bot disable <id> [--json]
tuios bot edit <id> [--soul] [--memory]
tuios bot logs <id> [--limit <n>] [--json]
tuios bot rm <id> [--yes] [--json]
```

See [CLI_REFERENCE.md](CLI_REFERENCE.md#tuios-bot) for every flag.
