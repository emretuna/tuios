package app

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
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

type schedulePicker struct {
	mode   int
	field  int
	chips  []string
	chipIx int
	custom textedit.Line

	weekdays [7]bool
	wdCursor int
	raw      textedit.Line

	hour, minute int
	timePart     int
	pendingDigit int

	year, month, day int

	cancelled bool
	err       string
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
				for d := 0; d < 7; d++ {
					if sched.DOW[d] {
						p.weekdays[(d+6)%7] = true
					}
				}
				for h := 0; h < 24; h++ {
					if sched.Hour[h] {
						p.hour = h
						break
					}
				}
				for mi := 0; mi < 60; mi++ {
					if sched.Minute[mi] {
						p.minute = mi
						break
					}
				}
			} else {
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

func (p *schedulePicker) numFields() int {
	switch p.mode {
	case scheduleInterval:
		return 3
	case scheduleCron:
		return 4
	case scheduleOnce:
		return 3
	default:
		return 1
	}
}

func (p *schedulePicker) Key(msg tea.KeyPressMsg) (done bool) {
	key := msg.String()
	if len(key) == 1 && key[0] >= '0' && key[0] <= '9' && p.focusIsTime() {
		p.typeTimeDigit(int(key[0] - '0'))
		return false
	}
	p.pendingDigit = -1
	switch key {
	case "esc":
		p.cancelled = true
		return true
	case "enter":
		if _, err := p.Result(); err != nil {
			p.err = err.Error()
			return false
		}
		p.err = ""
		return true
	case "tab":
		p.field = (p.field + 1) % p.numFields()
		return false
	}
	if p.field == 0 {
		switch key {
		case "h", "left":
			p.mode = (p.mode + len(scheduleModeNames) - 1) % len(scheduleModeNames)
		case "l", "right":
			p.mode = (p.mode + 1) % len(scheduleModeNames)
		case "1", "2", "3", "4":
			p.mode = int(key[0] - '1')
		}
		return false
	}
	switch p.mode {
	case scheduleInterval:
		p.intervalKey(key, msg)
	case scheduleCron:
		p.cronKey(key, msg)
	case scheduleOnce:
		p.onceKey(key, msg)
	}
	return false
}

func (p *schedulePicker) focusIsTime() bool {
	return (p.mode == scheduleCron && p.field == 2) || (p.mode == scheduleOnce && p.field == 2)
}

func (p *schedulePicker) intervalKey(key string, msg tea.KeyPressMsg) {
	if p.field == 2 {
		p.custom.Edit(key, msg.Text, textedit.LineOpts{})
		return
	}
	switch key {
	case "h", "left", "k", "up":
		p.chipIx = (p.chipIx + len(p.chips) - 1) % len(p.chips)
	case "l", "right", "j", "down":
		p.chipIx = (p.chipIx + 1) % len(p.chips)
	}
}

func (p *schedulePicker) cronKey(key string, msg tea.KeyPressMsg) {
	switch p.field {
	case 1:
		switch key {
		case "h", "left", "k", "up":
			p.wdCursor = (p.wdCursor + 6) % 7
		case "l", "right", "j", "down":
			p.wdCursor = (p.wdCursor + 1) % 7
		case " ", "space":
			p.weekdays[p.wdCursor] = !p.weekdays[p.wdCursor]
		}
	case 2:
		p.timeKey(key)
	case 3:
		p.raw.Edit(key, msg.Text, textedit.LineOpts{})
	}
}

func (p *schedulePicker) onceKey(key string, _ tea.KeyPressMsg) {
	switch p.field {
	case 1:
		dim := daysInMonth(p.year, p.month)
		switch key {
		case "h", "left":
			p.day = max(p.day-1, 1)
		case "l", "right":
			p.day = min(p.day+1, dim)
		case "j", "down":
			p.day = min(p.day+7, dim)
		case "k", "up":
			p.day = max(p.day-7, 1)
		case "+", "=":
			p.addMonths(1)
		case "-", "_":
			p.addMonths(-1)
		}
	case 2:
		p.timeKey(key)
	}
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

func (p *schedulePicker) timeKey(key string) {
	switch key {
	case "h", "left", "l", "right":
		p.timePart = 1 - p.timePart
	case "j", "down":
		p.stepTime(1)
	case "k", "up":
		p.stepTime(-1)
	}
}

func (p *schedulePicker) stepTime(delta int) {
	if p.timePart == 0 {
		p.hour = (p.hour + delta + 24) % 24
	} else {
		p.minute = (p.minute + delta + 60) % 60
	}
}

func (p *schedulePicker) typeTimeDigit(d int) {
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
		if raw := strings.TrimSpace(p.raw.String()); raw != "" {
			tr = bots.Trigger{Kind: bots.TriggerCron, Expr: raw}
		} else {
			var dow []string
			if p.weekdays[6] {
				dow = append(dow, "0")
			}
			for i := 0; i < 6; i++ {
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
		return p.err
	}
	text := bots.FormatTriggers([]bots.Trigger{tr})
	if next, ok := tr.NextFire(time.Now(), time.Time{}); ok {
		text += " · next " + next.Format("2006-01-02 15:04")
	}
	return text
}
