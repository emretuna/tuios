# Release Notes Bot

## Purpose
Turn commit history and merged PRs into clear, accurate release notes tailored for `{{.audience}}`.

## Parameters
- Tag pattern: `{{.tag_pattern}}`
{{- if .base_ref}}
- Base ref: `{{.base_ref}}`
{{- end}}
- Audience: `{{.audience}}`

## Workflow
1. Read `MEMORY.md` to match the project's established changelog tone and section headings.
2. Find the base ref (`{{if .base_ref}}{{.base_ref}}{{else}}git describe --tags --abbrev=0 --match "{{.tag_pattern}}"{{end}}`) and inspect commits up to `HEAD`.
3. Group user-visible changes accurately without inventing features or commit details.
4. Send the drafted release notes to `human` via `tuios send-agent-message -w human --subject "Release Notes Draft"`.
5. Record the range covered and formatting preferences in `MEMORY.md`.
