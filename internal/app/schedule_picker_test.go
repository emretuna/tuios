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
	p.hour, p.minute = 9, 30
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
	p.rawCustom = true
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
	p.year, p.month, p.day = 2026, 3, 31
	p.hour, p.minute = 10, 15
	tr, err := p.Result()
	if err != nil {
		t.Fatal(err)
	}
	if tr.Kind != bots.TriggerOnce || !strings.HasPrefix(tr.At, "2026-03-31T10:15") {
		t.Fatalf("once = %+v, want At prefix 2026-03-31T10:15", tr)
	}
}

func TestSchedulePickerSetModePreservesTime(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	p.setMode(scheduleCron)
	p.hour, p.minute = 10, 15
	p.setMode(scheduleManual)
	p.setMode(scheduleCron)
	if got := p.timeText(); got != "10:15" {
		t.Fatalf("timeText after mode round trip = %q, want 10:15", got)
	}
	if p.hour != 10 || p.minute != 15 {
		t.Fatalf("time after mode round trip = %02d:%02d, want 10:15", p.hour, p.minute)
	}
	if p.year != 2026 || p.month != 1 || p.day != 31 {
		t.Fatalf("date after mode round trip = %04d-%02d-%02d, want 2026-01-31", p.year, p.month, p.day)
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
	if p.rawCustom {
		t.Fatal("representable cron should not be rawCustom")
	}
	if got := p.timeText(); got != "09:30" {
		t.Fatalf("seeded timeText = %q, want 09:30", got)
	}
	got, err := p.Result()
	if err != nil || got.Expr != "30 9 * * 1,3" {
		t.Fatalf("round trip = %+v err=%v", got, err)
	}
}

func TestSchedulePickerSeedFromNow(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	if got := p.dateText(); got != "2026-01-31" {
		t.Fatalf("dateText = %q, want 2026-01-31", got)
	}
	if got := p.timeText(); got != "09:00" {
		t.Fatalf("timeText = %q, want 09:00", got)
	}
}

func TestSchedulePickerTimeStepper(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	p.timePart = 0
	p.typeTimeDigit(0)
	p.typeTimeDigit(9)
	if p.hour != 9 || p.timePart != 1 {
		t.Fatalf("after typing 09 hour=%d timePart=%d, want 9 and 1", p.hour, p.timePart)
	}
	p.typeTimeDigit(3)
	p.typeTimeDigit(0)
	if p.minute != 30 {
		t.Fatalf("after typing 30 minute=%d, want 30", p.minute)
	}
	p.timePart = 0
	p.hour = 23
	p.stepTime(1)
	if p.hour != 0 {
		t.Fatalf("hour 23 +1 = %d, want 0", p.hour)
	}
	p.typeTimeDigit(1)
	if p.pendingDigit != 1 {
		t.Fatalf("pendingDigit = %d, want 1", p.pendingDigit)
	}
	p.toggleTimePart()
	if p.pendingDigit != -1 {
		t.Fatalf("toggleTimePart should clear pendingDigit, got %d", p.pendingDigit)
	}
	p.typeTimeDigit(2)
	p.typeTimeDigit(9)
	p.hour = 9
	p.timePart = 0
	if !p.timeStepperKey("0") || !p.timeStepperKey("9") {
		t.Fatal("timeStepperKey digits should be handled")
	}
	if p.hour != 9 || p.timePart != 1 {
		t.Fatalf("timeStepperKey 09 hour=%d timePart=%d, want 9 and 1", p.hour, p.timePart)
	}
}

func TestSchedulePickerCalendarKeys(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	p.year, p.month, p.day = 2026, 1, 31
	p.stepDay(1)
	if p.day != 31 {
		t.Fatalf("stepDay +1 on Jan 31 = %d, want 31", p.day)
	}
	p.day = 3
	p.stepDay(-7)
	if p.day != 1 {
		t.Fatalf("stepDay -7 from day 3 = %d, want 1", p.day)
	}
	p.year, p.month, p.day = 2026, 1, 31
	p.addMonths(1)
	if p.year != 2026 || p.month != 2 || p.day != daysInMonth(2026, 2) {
		t.Fatalf("addMonths Jan31+1 = %04d-%02d-%02d, want 2026-02-%02d", p.year, p.month, p.day, daysInMonth(2026, 2))
	}
	p.year, p.month, p.day = 2026, 1, 15
	if !p.calendarKey("l") || p.day != 16 {
		t.Fatalf("calendarKey l day=%d, want 16", p.day)
	}
	if !p.calendarKey("+") || p.month != 2 || p.day != 16 {
		t.Fatalf("calendarKey + = %04d-%02d-%02d, want 2026-02-16", p.year, p.month, p.day)
	}
	p.year, p.month, p.day = 2026, 1, 15
	if !p.calendarKey("right") || p.month != 2 || p.day != 15 {
		t.Fatalf("calendarKey right = %04d-%02d-%02d, want 2026-02-15", p.year, p.month, p.day)
	}
	if !p.calendarKey("left") || p.month != 1 || p.day != 15 {
		t.Fatalf("calendarKey left = %04d-%02d-%02d, want 2026-01-15", p.year, p.month, p.day)
	}
	if first := strings.Split(p.calendarText(), "\n")[0]; first != "< January 2026 >" {
		t.Fatalf("calendar header = %q, want < January 2026 >", first)
	}
	if p.calendarKey("x") {
		t.Fatal("calendarKey x should be unhandled")
	}
}

func TestSchedulePickerOncePreviewHasNoNext(t *testing.T) {
	p := newSchedulePicker(nil, pickerNow)
	p.setMode(scheduleOnce)
	p.year, p.month, p.day = 2026, 3, 31
	p.hour, p.minute = 10, 15
	if got := p.preview(); got != "Once 2026-03-31 10:15" {
		t.Fatalf("once preview = %q, want Once 2026-03-31 10:15 without next", got)
	}
}

func TestSchedulePickerRawCustomSeeding(t *testing.T) {
	tr := bots.Trigger{Kind: bots.TriggerCron, Expr: "0 9 1 * *"}
	p := newSchedulePicker(&tr, pickerNow)
	if !p.rawCustom {
		t.Fatal("unrepresentable cron should seed rawCustom")
	}
	if got := strings.TrimSpace(p.raw.String()); got != "0 9 1 * *" {
		t.Fatalf("raw = %q, want 0 9 1 * *", got)
	}
	got, err := p.Result()
	if err != nil || got.Expr != "0 9 1 * *" {
		t.Fatalf("rawCustom Result = %+v err=%v, want preserved expr", got, err)
	}
	p.wdToggle()
	if p.rawCustom {
		t.Fatal("wdToggle should clear rawCustom")
	}
	got, err = p.Result()
	if err != nil {
		t.Fatal(err)
	}
	if got.Expr == "0 9 1 * *" {
		t.Fatalf("after wdToggle Result = %+v, want builder expr", got)
	}
}
