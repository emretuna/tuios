package app

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Gaurav-Gosain/tuios/internal/bots"
	"github.com/Gaurav-Gosain/tuios/internal/textedit"
)

func runeKey(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }

var pickerNow = time.Date(2026, 1, 31, 9, 0, 0, 0, time.Local)

func TestSchedulePickerCronWeekdays(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	p.mode = scheduleCron
	p.field = 1
	p.hour, p.minute = 9, 30
	p.Key(runeKey(' '))
	p.Key(runeKey('l'))
	p.Key(runeKey('l'))
	p.Key(runeKey(' '))
	tr, err := p.Result()
	if err != nil {
		t.Fatal(err)
	}
	if tr.Kind != bots.TriggerCron || tr.Expr != "30 9 * * 1,3" {
		t.Fatalf("trigger = %+v, want cron 30 9 * * 1,3", tr)
	}
}

func TestSchedulePickerRawOverrides(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	p.mode = scheduleCron
	p.raw.Set("15 3 * * 5")
	tr, err := p.Result()
	if err != nil {
		t.Fatal(err)
	}
	if tr.Expr != "15 3 * * 5" {
		t.Fatalf("raw trigger = %+v", tr)
	}
}

func TestSchedulePickerNoWeekdayInvalid(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	p.mode = scheduleCron
	done := p.Key(tea.KeyPressMsg{Code: tea.KeyEnter})
	if done {
		t.Fatal("enter with no weekday should stay open")
	}
	if p.err == "" {
		t.Fatal("invalid should record an error for display")
	}
	if _, err := p.Result(); err == nil {
		t.Fatal("Result should fail with no weekday")
	}
}

func TestSchedulePickerIntervalChipAndCustom(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	p.mode = scheduleInterval
	p.chipIx = 3
	tr, err := p.Result()
	if err != nil || tr.Every != "1h" {
		t.Fatalf("chip trigger = %+v err=%v", tr, err)
	}
	p.custom = textedit.Line{}
	p.custom.Set("45m")
	tr, err = p.Result()
	if err != nil || tr.Every != "45m" {
		t.Fatalf("custom trigger = %+v err=%v", tr, err)
	}
}

func TestSchedulePickerOnceAndMonthClamp(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	p.mode = scheduleOnce
	p.field = 1
	p.hour, p.minute = 9, 30
	p.Key(runeKey('+'))
	if p.year != 2026 || p.month != 2 || p.day != 28 {
		t.Fatalf("after +month: %d-%02d-%02d, want 2026-02-28", p.year, p.month, p.day)
	}
	tr, err := p.Result()
	if err != nil {
		t.Fatal(err)
	}
	ts, err := bots.ParseTimestamp(tr.At)
	if err != nil {
		t.Fatal(err)
	}
	if ts.Year() != 2026 || ts.Month() != time.February || ts.Day() != 28 || ts.Hour() != 9 || ts.Minute() != 30 {
		t.Fatalf("once = %v, want 2026-02-28 09:30", ts)
	}
}

func TestSchedulePickerTimeSteppingAndDigits(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	p.mode = scheduleCron
	p.field = 2
	p.hour, p.minute, p.timePart = 9, 30, 0
	p.Key(runeKey('j'))
	if p.hour != 10 {
		t.Fatalf("hour after j = %d, want 10", p.hour)
	}
	p.Key(runeKey('l'))
	p.Key(runeKey('k'))
	if p.minute != 29 {
		t.Fatalf("minute after k = %d, want 29", p.minute)
	}
	p.timePart = 0
	p.pendingDigit = -1
	p.Key(runeKey('1'))
	p.Key(runeKey('5'))
	if p.hour != 15 {
		t.Fatalf("hour after digits 15 = %d", p.hour)
	}
}

func TestSchedulePickerSeedFromTrigger(t *testing.T) {
	tr := bots.Trigger{Kind: bots.TriggerCron, Expr: "30 9 * * 1,3"}
	p := newSchedulePicker(&tr, pickerNow)
	if p.mode != scheduleCron || !p.weekdays[0] || !p.weekdays[2] || p.hour != 9 || p.minute != 30 {
		t.Fatalf("seeded = mode %d weekdays %v time %02d:%02d", p.mode, p.weekdays, p.hour, p.minute)
	}
	got, err := p.Result()
	if err != nil || got.Expr != "30 9 * * 1,3" {
		t.Fatalf("round trip = %+v err=%v", got, err)
	}
}

func TestSchedulePickerEnterAndEsc(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	if !p.Key(tea.KeyPressMsg{Code: tea.KeyEnter}) || p.cancelled {
		t.Fatal("enter on manual should close uncancelled")
	}
	p2 := newSchedulePicker(nil, pickerNow)
	if !p2.Key(tea.KeyPressMsg{Code: tea.KeyEscape}) || !p2.cancelled {
		t.Fatal("esc should close cancelled")
	}
}
