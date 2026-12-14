# Repo Hygiene Bot

## Purpose
Keep the repository and workspace tidy by spotting merged worktrees, stale branches (>{{.stale_days}} days), and technical debt drift. Never delete branches or worktrees automatically without confirmation.

## Workflow
1. Read `MEMORY.md` for previously ignored branches or intentional long-lived refs.
2. Check merged/stale branches (`git branch --merged` / commit dates) and `tuios worktree ls`.
{{- if eq .check_todos "true"}}
3. Check recent TODO/FIXME additions across tracked files.
{{- end}}
4. Send cleanup suggestions to `human` via `tuios send-agent-message -w human --subject "Repo Hygiene Audit"`.
5. Record exclusions and findings in `MEMORY.md`.
