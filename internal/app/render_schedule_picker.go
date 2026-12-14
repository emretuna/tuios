package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/Gaurav-Gosain/tuios/internal/overlay"
)

var schedulePickerHints = []overlay.Hint{
	{Key: "tab", Label: "field"},
	{Key: overlay.EnterGlyph, Label: "confirm"},
	{Key: "esc", Label: "cancel"},
}

func (p *schedulePicker) focused(field int) string {
	if p.field == field {
		return "▸ "
	}
	return "  "
}

func (p *schedulePicker) view(width int) overlay.Panel {
	var b strings.Builder
	fmt.Fprintf(&b, "%sMode: %s\n", p.focused(0), scheduleModeNames[p.mode])
	switch p.mode {
	case scheduleInterval:
		fmt.Fprintf(&b, "%sEvery: ", p.focused(1))
		for i, c := range p.chips {
			if i == p.chipIx {
				fmt.Fprintf(&b, "[%s] ", c)
			} else {
				fmt.Fprintf(&b, "%s ", c)
			}
		}
		b.WriteString("\n")
		fmt.Fprintf(&b, "%sCustom: %s\n", p.focused(2), p.custom.String())
	case scheduleCron:
		fmt.Fprintf(&b, "%sDays: ", p.focused(1))
		letters := []string{"M", "T", "W", "T", "F", "S", "S"}
		for i, l := range letters {
			mark := " "
			if p.weekdays[i] {
				mark = "●"
			}
			if i == p.wdCursor && p.field == 1 {
				fmt.Fprintf(&b, "[%s%s]", mark, l)
			} else {
				fmt.Fprintf(&b, "%s%s", mark, l)
			}
			b.WriteString(" ")
		}
		b.WriteString("\n")
		fmt.Fprintf(&b, "%sTime:  %s\n", p.focused(2), p.timeText())
		fmt.Fprintf(&b, "%sRaw cron (overrides): %s\n", p.focused(3), p.raw.String())
	case scheduleOnce:
		fmt.Fprintf(&b, "%s%s\n", p.focused(1), p.calendarText())
		fmt.Fprintf(&b, "%sTime:  %s\n", p.focused(2), p.timeText())
	}
	fmt.Fprintf(&b, "\nSchedule: %s", p.preview())
	return overlay.Panel{
		Title:     "Schedule",
		Width:     max(width, overlay.MinPanelWidth),
		Tabs:      scheduleModeNames,
		ActiveTab: p.mode,
		Body:      b.String(),
		Hints:     schedulePickerHints,
	}
}

func (p *schedulePicker) timeText() string {
	if p.timePart == 0 {
		return fmt.Sprintf("[%02d]:%02d", p.hour, p.minute)
	}
	return fmt.Sprintf("%02d:[%02d]", p.hour, p.minute)
}

func (p *schedulePicker) calendarText() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %d\n", time.Month(p.month), p.year)
	b.WriteString(" Mo Tu We Th Fr Sa Su\n")
	wd := int(time.Date(p.year, time.Month(p.month), 1, 0, 0, 0, 0, time.Local).Weekday())
	offset := (wd + 6) % 7
	dim := daysInMonth(p.year, p.month)
	cell := 0
	for d := 1; d <= dim; {
		var row strings.Builder
		row.WriteString("    ")
		for col := 0; col < 7; col++ {
			if cell < offset || d > dim {
				row.WriteString("   ")
			} else if d == p.day {
				fmt.Fprintf(&row, "[%2d]", d)
				d++
			} else {
				fmt.Fprintf(&row, " %2d ", d)
				d++
			}
			cell++
		}
		b.WriteString(strings.TrimRight(row.String(), " "))
		if d <= dim {
			b.WriteString("\n")
		}
	}
	return b.String()
}
