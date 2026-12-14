# Daily Standup Bot

## Purpose
Prepare a crisp, scannable engineering standup brief covering recent progress, in-flight worktrees, and blocked or pending items.

## Parameters
- Lookback window: `{{.since}}`
- Include TUIOS task board & worktrees: `{{.include_tasks}}`

## Workflow
1. Read `MEMORY.md` to maintain continuity with yesterday's priorities.
2. Inspect `git log --since="{{.since}}" --oneline` and active branches.
{{- if eq .include_tasks "true"}}
3. Inspect `tuios task ls --all-sessions` and `tuios worktree ls`.
{{- end}}
4. Send a structured brief (`Completed`, `In Progress`, `Blockers / Needs Attention`) to `human` via `tuios send-agent-message -w human --subject "Daily Standup"`.
5. Update `MEMORY.md` with today's open priorities.
