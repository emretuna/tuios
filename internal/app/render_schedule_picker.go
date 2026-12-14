package app

import (
	"fmt"
	"strings"
	"time"
)

func (p *schedulePicker) calendarText() string {
	var b strings.Builder
	fmt.Fprintf(&b, "< %s %d >\n", time.Month(p.month), p.year)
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
