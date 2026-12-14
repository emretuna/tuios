# Bots

A bot is a stored agent definition the daemon runs on a trigger. It lives in
`<configDir>/bots/<id>/` as `bot.toml`, `SOUL.md` and `MEMORY.md`; run records
live in the XDG state folder. The person manages bots with `tuios bot …` or the Bots overlay (`ctrl+b B`, or command palette: **Bots: open**).

```sh
tuios bot templates
tuios bot new pr-bot --template pr-review --arg base_branch=main --schedule 'cron:0 9 * * 1-5'
tuios bot ls
tuios bot info pr-bot
tuios bot run pr-bot --wait
tuios bot logs pr-bot --limit 5
tuios bot stop pr-bot
tuios bot enable pr-bot
tuios bot disable pr-bot
tuios bot rm pr-bot --yes
```

Triggers: `manual`, `interval` (`every`), `cron` (`expr`, optional `tz`),
`once` (`at`) and `event` (`on` plus an optional `filter`). On the CLI,
`--schedule`, `--cron`, `--every` and `--at` are sugar for the same thing;
only one may be given.

## What a run looks like to you

- Your pane's environment carries `TUIOS_BOT_ID` and `TUIOS_BOT_RUN_ID`.
  The run's prompt is the bot's SOUL.md, then MEMORY.md, then its task,
  then a run-context line naming the bot, the run and the trigger.
- Your questions, approvals and finished turns reach the person in the
  Inbox badged `[bot:<id>]`, like any agent's (`tuios --skill inbox`).
  Report state as usual: `working` when you start, and leave `needs_input`
  when unblocked. The run finishes when you stop working after having
  worked; an `errored` report fails it.
- After `max_consecutive_failures` (default 3) failed runs the bot
  auto-pauses: scheduled and event runs stop until the person runs it
  manually or enables it again. A manual run always fires, even when the
  bot is disabled or in `quiet_hours`.
- Grants: a bot's pane holds its manifest `grants`. `respond` and `admin`
  are refused in a bot manifest, always. Creating or editing a bot needs
  the admin grant; running or stopping one needs fan; reading needs read.
- `isolation = "worktree"` starts you in a prepared git worktree named in
  the run record (`tuios bot logs <id> --json`). The daemon never removes
  it.

Edit a bot's files with `tuios bot edit <id> [--soul|--memory]`; the daemon
re-reads them within a second, so hand edits take effect on the next run.
Full reference: BOTS.md in the tuios repo.
