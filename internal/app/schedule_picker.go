package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/Gaurav-Gosain/tuios/internal/bots"
	"github.com/Gaurav-Gosain/tuios/internal/errfmt"
	"github.com/Gaurav-Gosain/tuios/internal/textedit"
)

const (
	scheduleManual   = 0
	scheduleInterval = 1
	scheduleCron     = 2
	scheduleOnce     = 3
)

var scheduleModeNames = []string{"Manual", "Interval", "Cron", "Date & Time"}

var scheduleIntervalChips = []string{"5m", "15m", "30m", "1h", "6h", "24h"}

var scheduleWeekdayNames = []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}

type schedulePicker struct {
	mode   int
	chips  []string
	chipIx int
	custom textedit.Line

	weekdays  [7]bool
	wdCursor  int
	raw       textedit.Line
	rawCustom bool

	hour, minute int
	timePart     int
	pendingDigit int

	year, month, day int
}

func newSchedulePicker(initial *bots.Trigger, now time.Time) *schedulePicker {
	p := &schedulePicker{
		mode: scheduleManual, chips: scheduleIntervalChips, chipIx: 2,
		hour: now.Hour(), minute: now.Minute(), pendingDigit: -1,
		year: now.Year(), month: int(now.Month()), day: now.Day(),
	}
	if initial != nil {
		switch initial.Kind {
		case bots.TriggerInterval:
			p.mode = scheduleInterval
			p.chipIx = 0
			found := false
			for i, c := range p.chips {
				if c == initial.Every {
					p.chipIx = i
					found = true
				}
			}
			if !found {
				p.custom.Set(initial.Every)
			}
		case bots.TriggerCron:
			p.mode = scheduleCron
			if sched, err := bots.ParseCron(initial.Expr); err == nil {
				for d := range 7 {
					if sched.DOW[d] {
						p.weekdays[(d+6)%7] = true
					}
				}
				for h := range 24 {
					if sched.Hour[h] {
						p.hour = h
						break
					}
				}
				for mi := range 60 {
					if sched.Minute[mi] {
						p.minute = mi
						break
					}
				}
				if !cronRepresentable(sched) {
					p.rawCustom = true
					p.raw.Set(initial.Expr)
				}
			} else {
				p.rawCustom = true
				p.raw.Set(initial.Expr)
			}
		case bots.TriggerOnce:
			p.mode = scheduleOnce
			if ts, err := bots.ParseTimestamp(initial.At); err == nil {
				p.year, p.month, p.day = ts.Year(), int(ts.Month()), ts.Day()
				p.hour, p.minute = ts.Hour(), ts.Minute()
			}
		}
	}
	return p
}

func (p *schedulePicker) setMode(i int) {
	if i < 0 || i >= len(scheduleModeNames) {
		return
	}
	p.mode = i
	p.pendingDigit = -1
}

func (p *schedulePicker) wdMove(delta int) {
	p.wdCursor = ((p.wdCursor+delta)%7 + 7) % 7
}

func (p *schedulePicker) wdToggle() {
	p.weekdays[p.wdCursor] = !p.weekdays[p.wdCursor]
	p.rawCustom = false
}

func cronRepresentable(s *bots.CronSchedule) bool {
	minutes, hours := 0, 0
	for _, on := range s.Minute {
		if on {
			minutes++
		}
	}
	for _, on := range s.Hour {
		if on {
			hours++
		}
	}
	if minutes != 1 || hours != 1 {
		return false
	}
	for d := 1; d <= 31; d++ {
		if !s.DOM[d] {
			return false
		}
	}
	for m := 1; m <= 12; m++ {
		if !s.Month[m] {
			return false
		}
	}
	return true
}

func (p *schedulePicker) toggleTimePart() {
	p.timePart = 1 - p.timePart
	p.pendingDigit = -1
}

func (p *schedulePicker) stepTime(delta int) {
	p.rawCustom = false
	if p.timePart == 0 {
		p.hour = (p.hour + delta + 24) % 24
	} else {
		p.minute = (p.minute + delta + 60) % 60
	}
}

func (p *schedulePicker) typeTimeDigit(d int) {
	p.rawCustom = false
	if p.timePart == 0 {
		if p.pendingDigit >= 0 {
			p.hour = min(p.pendingDigit*10+d, 23)
			p.pendingDigit = -1
			p.timePart = 1
		} else {
			p.pendingDigit = d
		}
	} else {
		if p.pendingDigit >= 0 {
			p.minute = min(p.pendingDigit*10+d, 59)
			p.pendingDigit = -1
		} else {
			p.pendingDigit = d
		}
	}
}

func (p *schedulePicker) stepDay(delta int) {
	p.day = min(max(p.day+delta, 1), daysInMonth(p.year, p.month))
}

func (p *schedulePicker) addMonths(delta int) {
	m := p.month + delta
	y := p.year
	for m > 12 {
		m -= 12
		y++
	}
	for m < 1 {
		m += 12
		y--
	}
	p.year, p.month = y, m
	if dim := daysInMonth(y, m); p.day > dim {
		p.day = dim
	}
}

func (p *schedulePicker) calendarKey(key string) bool {
	switch key {
	case "h":
		p.stepDay(-1)
	case "l":
		p.stepDay(1)
	case "left":
		p.addMonths(-1)
	case "right":
		p.addMonths(1)
	case "j", "down":
		p.stepDay(7)
	case "k", "up":
		p.stepDay(-7)
	case "+", "=":
		p.addMonths(1)
	case "-", "_":
		p.addMonths(-1)
	default:
		return false
	}
	return true
}

func (p *schedulePicker) timeStepperKey(key string) bool {
	if len(key) == 1 && key[0] >= '0' && key[0] <= '9' {
		p.typeTimeDigit(int(key[0] - '0'))
		return true
	}
	switch key {
	case "h", "left", "l", "right":
		p.toggleTimePart()
	case "j", "down":
		p.stepTime(1)
	case "k", "up":
		p.stepTime(-1)
	default:
		return false
	}
	return true
}

func (p *schedulePicker) timeText() string {
	return fmt.Sprintf("%02d:%02d", p.hour, p.minute)
}

func (p *schedulePicker) dateText() string {
	return fmt.Sprintf("%04d-%02d-%02d", p.year, p.month, p.day)
}

func (p *schedulePicker) weekdaySummary() string {
	var days []string
	for i, on := range p.weekdays {
		if on {
			days = append(days, scheduleWeekdayNames[i])
		}
	}
	if len(days) == 0 {
		return "—"
	}
	return strings.Join(days, ", ")
}

func daysInMonth(year, month int) int {
	return time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.Local).Day()
}

func (p *schedulePicker) Result() (bots.Trigger, error) {
	var tr bots.Trigger
	switch p.mode {
	case scheduleInterval:
		every := strings.TrimSpace(p.custom.String())
		if every == "" {
			every = p.chips[p.chipIx]
		}
		tr = bots.Trigger{Kind: bots.TriggerInterval, Every: every}
	case scheduleCron:
		raw := ""
		if p.rawCustom {
			raw = strings.TrimSpace(p.raw.String())
		}
		if raw != "" {
			tr = bots.Trigger{Kind: bots.TriggerCron, Expr: raw}
		} else {
			var dow []string
			if p.weekdays[6] {
				dow = append(dow, "0")
			}
			for i := range 6 {
				if p.weekdays[i] {
					dow = append(dow, fmt.Sprint(i+1))
				}
			}
			if len(dow) == 0 {
				return bots.Trigger{}, errfmt.Errorf("pick at least one weekday")
			}
			tr = bots.Trigger{Kind: bots.TriggerCron, Expr: fmt.Sprintf("%d %d * * %s", p.minute, p.hour, strings.Join(dow, ","))}
		}
	case scheduleOnce:
		ts := time.Date(p.year, time.Month(p.month), p.day, p.hour, p.minute, 0, 0, time.Local)
		tr = bots.Trigger{Kind: bots.TriggerOnce, At: ts.Format(time.RFC3339)}
	default:
		tr = bots.Trigger{Kind: bots.TriggerManual}
	}
	if err := tr.Validate(); err != nil {
		return bots.Trigger{}, err
	}
	return tr, nil
}

func (p *schedulePicker) preview() string {
	tr, err := p.Result()
	if err != nil {
		return err.Error()
	}
	text := bots.FormatTriggers([]bots.Trigger{tr})
	if tr.Kind != bots.TriggerOnce {
		if next, ok := tr.NextFire(time.Now(), time.Time{}); ok {
			text += " · next " + next.Format("2006-01-02 15:04")
		}
	}
	return text
}
