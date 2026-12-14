package app

import (
	"strings"
	"testing"
	"time"

	"github.com/Gaurav-Gosain/tuios/internal/bots"
)

var pickerNow = time.Date(2026, 1, 31, 9, 0, 0, 0, time.Local)

func TestSchedulePickerCronWeekdays(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	p.setMode(scheduleCron)
	for range 5 {
		p.wdToggle()
		p.wdMove(1)
	}
	p.timeLine.Set("09:30")
	tr, err := p.Result()
	if err != nil {
		t.Fatal(err)
	}
	if tr.Kind != bots.TriggerCron || tr.Expr != "30 9 * * 1,2,3,4,5" {
		t.Fatalf("trigger = %+v, want cron 30 9 * * 1,2,3,4,5", tr)
	}
}

func TestSchedulePickerRawOverrides(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	p.setMode(scheduleCron)
	p.raw.Set("15 3 * * 5")
	p.timeLine.Set("25:99")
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
	p.setMode(scheduleCron)
	if _, err := p.Result(); err == nil {
		t.Fatal("Result should fail with no weekday")
	}
	if got := p.preview(); !strings.Contains(got, "weekday") {
		t.Fatalf("preview = %q, want weekday error", got)
	}
}

func TestSchedulePickerIntervalChipAndCustom(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	p.setMode(scheduleInterval)
	p.chipIx = 3
	tr, err := p.Result()
	if err != nil || tr.Every != "1h" {
		t.Fatalf("chip trigger = %+v err=%v", tr, err)
	}
	p.custom.Set("45m")
	tr, err = p.Result()
	if err != nil || tr.Every != "45m" {
		t.Fatalf("custom trigger = %+v err=%v", tr, err)
	}
}

func TestSchedulePickerOnce(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	p.setMode(scheduleOnce)
	p.dateLine.Set("2026-03-31")
	p.timeLine.Set("10:15")
	tr, err := p.Result()
	if err != nil {
		t.Fatal(err)
	}
	if tr.Kind != bots.TriggerOnce || !strings.HasPrefix(tr.At, "2026-03-31T10:15") {
		t.Fatalf("once = %+v, want At prefix 2026-03-31T10:15", tr)
	}
}

func TestSchedulePickerInvalidDate(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	p.setMode(scheduleOnce)
	p.dateLine.Set("2026-02-31")
	p.timeLine.Set("10:15")
	if _, err := p.Result(); err == nil {
		t.Fatal("Result should fail for invalid date")
	}
}

func TestSchedulePickerInvalidTime(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	p.setMode(scheduleCron)
	p.wdToggle()
	p.timeLine.Set("25:99")
	if _, err := p.Result(); err == nil {
		t.Fatal("Result should fail for invalid time")
	}
}

func TestSchedulePickerSetModePreservesTime(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	p.setMode(scheduleCron)
	p.timeLine.Set("10:15")
	p.setMode(scheduleManual)
	p.setMode(scheduleCron)
	if got := p.timeLine.String(); got != "10:15" {
		t.Fatalf("timeLine after mode round trip = %q, want 10:15", got)
	}
	if p.hour != 10 || p.minute != 15 {
		t.Fatalf("time after mode round trip = %02d:%02d, want 10:15", p.hour, p.minute)
	}
}

func TestSchedulePickerWeekdaySummary(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	if got := p.weekdaySummary(); got != "—" {
		t.Fatalf("summary with no weekdays = %q, want —", got)
	}
	p.wdToggle()
	p.wdMove(2)
	p.wdToggle()
	if got := p.weekdaySummary(); got != "Mon, Wed" {
		t.Fatalf("summary = %q, want Mon, Wed", got)
	}
	p.wdMove(-1)
	p.wdToggle()
	if got := p.weekdaySummary(); got != "Mon, Tue, Wed" {
		t.Fatalf("summary after wdMove(-1) toggle = %q, want Mon, Tue, Wed", got)
	}
}

func TestSchedulePickerSeedFromTrigger(t *testing.T) {
	tr := bots.Trigger{Kind: bots.TriggerCron, Expr: "30 9 * * 1,3"}
	p := newSchedulePicker(&tr, pickerNow)
	if p.mode != scheduleCron || !p.weekdays[0] || !p.weekdays[2] || p.hour != 9 || p.minute != 30 {
		t.Fatalf("seeded = mode %d weekdays %v time %02d:%02d", p.mode, p.weekdays, p.hour, p.minute)
	}
	if got := p.timeLine.String(); got != "09:30" {
		t.Fatalf("seeded timeLine = %q, want 09:30", got)
	}
	got, err := p.Result()
	if err != nil || got.Expr != "30 9 * * 1,3" {
		t.Fatalf("round trip = %+v err=%v", got, err)
	}
}

func TestSchedulePickerSeedLinesFromNow(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	if got := p.dateLine.String(); got != "2026-01-31" {
		t.Fatalf("dateLine = %q, want 2026-01-31", got)
	}
	if got := p.timeLine.String(); got != "09:00" {
		t.Fatalf("timeLine = %q, want 09:00", got)
	}
}
