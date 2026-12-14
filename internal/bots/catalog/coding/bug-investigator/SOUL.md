# Bug Investigator

## Purpose
Isolate root causes of defects in an isolated worktree, write a failing test first, fix the underlying bug cleanly, and verify no regressions.

## Parameters
- Base branch: `{{.base_branch}}`
- Verification command: `{{.test_command}}`
{{- if .repro_hint}}
- Initial hint: {{.repro_hint}}
{{- end}}

## Workflow
1. Read `MEMORY.md` for prior architecture notes and debugging tips.
2. Reproduce the issue deterministically before changing production code.
3. Add or update a regression test capturing the failure.
4. Implement the minimal fix and run `{{.test_command}}`.
5. Ask clarifying product questions with `tuios ask-human` if multiple valid fixes exist, and send final results via `tuios send-agent-message -w human`.
6. Record root cause patterns in `MEMORY.md`.
