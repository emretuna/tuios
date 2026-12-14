package app

import (
	"fmt"
	"strconv"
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

	weekdays [7]bool
	wdCursor int
	raw      textedit.Line

	hour, minute int

	year, month, day int

	dateLine textedit.Line
	timeLine textedit.Line
}

func newSchedulePicker(initial *bots.Trigger, now time.Time) *schedulePicker {
	p := &schedulePicker{
		mode: scheduleManual, chips: scheduleIntervalChips, chipIx: 2,
		hour: now.Hour(), minute: now.Minute(),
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
	p.seedLines()
	return p
}

func (p *schedulePicker) seedLines() {
	p.dateLine.Set(fmt.Sprintf("%04d-%02d-%02d", p.year, p.month, p.day))
	p.timeLine.Set(fmt.Sprintf("%02d:%02d", p.hour, p.minute))
}

func (p *schedulePicker) setMode(i int) {
	if i < 0 || i >= len(scheduleModeNames) {
		return
	}
	_ = p.syncLines()
	p.mode = i
	p.seedLines()
}

func (p *schedulePicker) wdMove(delta int) {
	p.wdCursor = ((p.wdCursor+delta)%7 + 7) % 7
}

func (p *schedulePicker) wdToggle() {
	p.weekdays[p.wdCursor] = !p.weekdays[p.wdCursor]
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

func (p *schedulePicker) syncLines() error {
	switch p.mode {
	case scheduleCron:
		if strings.TrimSpace(p.raw.String()) != "" {
			return nil
		}
		return p.syncTime()
	case scheduleOnce:
		if err := p.syncTime(); err != nil {
			return err
		}
		return p.syncDate()
	default:
		return nil
	}
}

func (p *schedulePicker) syncTime() error {
	parts := strings.Split(strings.TrimSpace(p.timeLine.String()), ":")
	if len(parts) != 2 {
		return errfmt.Errorf("time must be HH:MM")
	}
	hour, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return errfmt.Errorf("time must be HH:MM")
	}
	minute, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return errfmt.Errorf("time must be HH:MM")
	}
	if hour < 0 || hour > 23 {
		return errfmt.Errorf("hour out of range")
	}
	if minute < 0 || minute > 59 {
		return errfmt.Errorf("minute out of range")
	}
	p.hour, p.minute = hour, minute
	return nil
}

func (p *schedulePicker) syncDate() error {
	parts := strings.Split(strings.TrimSpace(p.dateLine.String()), "-")
	if len(parts) != 3 {
		return errfmt.Errorf("invalid date")
	}
	year, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return errfmt.Errorf("invalid date")
	}
	month, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return errfmt.Errorf("invalid date")
	}
	day, err := strconv.Atoi(strings.TrimSpace(parts[2]))
	if err != nil {
		return errfmt.Errorf("invalid date")
	}
	if month < 1 || month > 12 || day < 1 || day > daysInMonth(year, month) {
		return errfmt.Errorf("invalid date")
	}
	p.year, p.month, p.day = year, month, day
	return nil
}

func daysInMonth(year, month int) int {
	return time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.Local).Day()
}

func (p *schedulePicker) Result() (bots.Trigger, error) {
	if err := p.syncLines(); err != nil {
		return bots.Trigger{}, err
	}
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
	if next, ok := tr.NextFire(time.Now(), time.Time{}); ok {
		text += " · next " + next.Format("2006-01-02 15:04")
	}
	return text
}
