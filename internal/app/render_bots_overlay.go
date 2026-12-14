package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/Gaurav-Gosain/tuios/internal/bots"
	"github.com/Gaurav-Gosain/tuios/internal/overlay"
)

var botListHints = []overlay.Hint{
	{Key: "r", Label: "run"},
	{Key: "e", Label: "enable/disable"},
	{Key: "n", Label: "new"},
	{Key: overlay.EnterGlyph, Label: "edit"},
	{Key: "l", Label: "logs"},
	{Key: "d", Label: "delete"},
	{Key: "s", Label: "soul"},
	{Key: "m", Label: "memory"},
	{Key: "esc", Label: "close"},
}

var botFormHints = []overlay.Hint{
	{Key: "tab", Label: "field"},
	{Key: "←/→", Label: "choose"},
	{Key: overlay.EnterGlyph, Label: "next/pick schedule"},
	{Key: "^s", Label: "save"},
	{Key: "esc", Label: "cancel"},
}

var botLogsHints = []overlay.Hint{
	{Key: overlay.EnterGlyph, Label: "jump to pane"},
	{Key: "esc", Label: "back"},
}

func (m *OS) renderBots() (string, overlay.Geometry, []overlayRowHit) {
	pal := m.overlayUI()
	width := m.panelWidth(72)
	st := &m.bots
	if st.picker != nil {
		panel := st.picker.view(width)
		content, geo := panel.Render(pal)
		return content, geo, nil
	}
	var body strings.Builder
	var hints []overlay.Hint
	title := "Bots"
	switch st.mode {
	case botModeForm:
		hints = botFormHints
		if st.form.editing() {
			title = "Edit bot " + st.form.editingID
		} else {
			title = "New bot"
		}
		for i, field := range st.form.fields {
			marker := "  "
			if i == st.form.cursor {
				marker = "▸ "
			}
			value := botFieldValue(field, &st.form)
			if field.kind == botFieldText && i == st.form.cursor {
				value += "▌"
			}
			fmt.Fprintf(&body, "%s%s: %s\n", marker, field.label, value)
		}
	case botModeLogs:
		hints = botLogsHints
		title = "Logs · " + st.logsFor
		if len(st.logs) == 0 {
			body.WriteString("No runs yet.\n")
		}
		for i, r := range st.logs {
			marker := "  "
			if i == st.logsCursor {
				marker = "▸ "
			}
			detail := r.Summary
			if r.Error != "" {
				detail = r.Error
			}
			fmt.Fprintf(&body, "%s%s · %s · %s · %s/%s · %s\n", marker,
				time.Unix(0, r.StartedAt).Format("2006-01-02 15:04"), r.Status, r.Trigger, r.Session, r.WindowID, detail)
		}
	default:
		hints = botListHints
		if len(st.rows) == 0 {
			body.WriteString("No bots yet. Press n to create one.\n")
		}
		for i, row := range st.rows {
			marker := "  "
			if i == st.cursor {
				marker = "▸ "
			}
			fmt.Fprintf(&body, "%s%s (%s) · [%s] · %s", marker, row.manifest.Name, row.manifest.ID, row.manifest.RuntimeMode, bots.FormatTriggers(row.manifest.Triggers))
			if row.manifest.Cwd != "" {
				fmt.Fprintf(&body, " · %s", row.manifest.Cwd)
			}
			fmt.Fprintf(&body, " · %s", botRowStatus(row))
			if row.nextRunAt > 0 {
				fmt.Fprintf(&body, " · next %s", time.Unix(0, row.nextRunAt).Format("2006-01-02 15:04"))
			}
			body.WriteString("\n")
		}
	}
	if st.confirmDelete {
		if row, ok := m.selectedBot(); ok {
			fmt.Fprintf(&body, "\nDelete bot %s? Press y to delete, n to cancel.\n", row.manifest.ID)
		}
	}
	if st.err != "" {
		fmt.Fprintf(&body, "\n%s\n", st.err)
	}
	panel := overlay.Panel{Title: title, Width: width, Body: body.String(), Hints: hints}
	content, geo := panel.Render(pal)
	return content, geo, nil
}
