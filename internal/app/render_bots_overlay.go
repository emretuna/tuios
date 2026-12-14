package app

import (
	"fmt"
	"strings"

	"github.com/Gaurav-Gosain/tuios/internal/overlay"
)

var botFormHints = []overlay.Hint{
	{Key: "tab", Label: "field"},
	{Key: "←/→", Label: "choose"},
	{Key: overlay.EnterGlyph, Label: "next/pick schedule"},
	{Key: "^s", Label: "save"},
	{Key: "esc", Label: "cancel"},
}

func (m *OS) renderBots() (string, overlay.Geometry, []overlayRowHit) {
	pal := m.overlayUI()
	width := m.panelWidth(72)
	st := &m.bots
	st.viewActive = false
	if st.picker != nil {
		panel := st.picker.view(width)
		content, geo := panel.Render(pal)
		return content, geo, nil
	}
	var body strings.Builder
	var title string
	hints := botFormHints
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
	if st.err != "" {
		fmt.Fprintf(&body, "\n%s\n", st.err)
	}
	panel := overlay.Panel{Title: title, Width: width, Body: body.String(), Hints: hints}
	content, geo := panel.Render(pal)
	return content, geo, nil
}
