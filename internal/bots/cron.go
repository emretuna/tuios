package bots

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Gaurav-Gosain/tuios/internal/errfmt"
)

// CronSchedule represents a parsed 5-field cron expression.
type CronSchedule struct {
	Expr   string
	Minute [60]bool
	Hour   [24]bool
	DOM    [32]bool
	Month  [13]bool
	DOW    [7]bool
	AnyDOM bool
	AnyDOW bool
}

// ParseCron parses a standard 5-field cron expression or @hourly/@daily/@weekly/@monthly alias.
func ParseCron(expr string) (*CronSchedule, error) {
	raw := strings.TrimSpace(expr)
	switch strings.ToLower(raw) {
	case "@hourly":
		raw = "0 * * * *"
	case "@daily", "@midnight":
		raw = "0 0 * * *"
	case "@weekly":
		raw = "0 0 * * 0"
	case "@monthly":
		raw = "0 0 1 * *"
	}
	fields := strings.Fields(raw)
	if len(fields) != 5 {
		return nil, errfmt.Errorf("cron expression %q must have 5 fields", expr)
	}
	s := &CronSchedule{
		Expr:   expr,
		AnyDOM: fields[2] == "*",
		AnyDOW: fields[4] == "*",
	}
	if err := parseCronField(fields[0], 0, 59, s.Minute[:]); err != nil {
		return nil, errfmt.Errorf("cron minute: %w", err)
	}
	if err := parseCronField(fields[1], 0, 23, s.Hour[:]); err != nil {
		return nil, errfmt.Errorf("cron hour: %w", err)
	}
	if err := parseCronField(fields[2], 1, 31, s.DOM[:]); err != nil {
		return nil, errfmt.Errorf("cron day-of-month: %w", err)
	}
	if err := parseCronField(fields[3], 1, 12, s.Month[:]); err != nil {
		return nil, errfmt.Errorf("cron month: %w", err)
	}
	if err := parseCronDOW(fields[4], s.DOW[:]); err != nil {
		return nil, errfmt.Errorf("cron day-of-week: %w", err)
	}
	return s, nil
}

func parseCronDOW(field string, dst []bool) error {
	var tmp [8]bool
	if err := parseCronField(field, 0, 7, tmp[:]); err != nil {
		return err
	}
	for i := 0; i < 7; i++ {
		dst[i] = tmp[i]
	}
	if tmp[7] {
		dst[0] = true
	}
	return nil
}

func parseCronField(field string, minVal, maxVal int, dst []bool) error {
	for part := range strings.SplitSeq(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return errfmt.Errorf("empty field part")
		}
		step := 1
		rangePart := part
		if base, stepStr, ok := strings.Cut(part, "/"); ok {
			rangePart = base
			n, err := strconv.Atoi(stepStr)
			if err != nil || n <= 0 {
				return errfmt.Errorf("invalid step %q", stepStr)
			}
			step = n
		}
		var lo, hi int
		switch {
		case rangePart == "*":
			lo, hi = minVal, maxVal
		case strings.Contains(rangePart, "-"):
			aStr, bStr, _ := strings.Cut(rangePart, "-")
			a, err1 := strconv.Atoi(aStr)
			b, err2 := strconv.Atoi(bStr)
			if err1 != nil || err2 != nil || a < minVal || b > maxVal || a > b {
				return errfmt.Errorf("invalid range %q", rangePart)
			}
			lo, hi = a, b
		default:
			v, err := strconv.Atoi(rangePart)
			if err != nil || v < minVal || v > maxVal {
				return errfmt.Errorf("invalid value %q", rangePart)
			}
			lo, hi = v, v
		}
		for v := lo; v <= hi; v += step {
			dst[v] = true
		}
	}
	return nil
}

// Next returns the next time strictly after t matching the cron schedule.
func (s *CronSchedule) Next(after time.Time) (time.Time, bool) {
	t := after.Truncate(time.Minute).Add(time.Minute)
	limit := t.Add(4 * 366 * 24 * time.Hour)
	for !t.After(limit) {
		if !s.Month[t.Month()] {
			nextMonth := time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, t.Location())
			t = nextMonth
			continue
		}
		if !s.dayMatches(t) {
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location())
			continue
		}
		if !s.Hour[t.Hour()] {
			t = t.Add(time.Duration(60-t.Minute()) * time.Minute)
			continue
		}
		if !s.Minute[t.Minute()] {
			t = t.Add(time.Minute)
			continue
		}
		return t, true
	}
	return time.Time{}, false
}

func (s *CronSchedule) dayMatches(t time.Time) bool {
	domMatch := s.DOM[t.Day()]
	dowMatch := s.DOW[t.Weekday()]
	if s.AnyDOM && s.AnyDOW {
		return true
	}
	if s.AnyDOM {
		return dowMatch
	}
	if s.AnyDOW {
		return domMatch
	}
	return domMatch || dowMatch
}

// ParseTimestamp parses an RFC3339 or local "YYYY-MM-DD HH:MM" timestamp.
func ParseTimestamp(s string) (time.Time, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return time.Time{}, errfmt.Errorf("timestamp cannot be empty")
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02 15:04"} {
		if layout == time.RFC3339 {
			if ts, err := time.Parse(layout, raw); err == nil {
				return ts, nil
			}
			continue
		}
		if ts, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			return ts, nil
		}
	}
	return time.Time{}, errfmt.Errorf("invalid timestamp %q: want RFC3339 or YYYY-MM-DD HH:MM", s)
}

// NextFire returns the next scheduled firing time after now for a trigger.
func (t Trigger) NextFire(now, lastRun time.Time) (time.Time, bool) {
	switch t.Kind {
	case TriggerInterval:
		d, err := time.ParseDuration(t.Every)
		if err != nil || d <= 0 {
			return time.Time{}, false
		}
		if lastRun.IsZero() {
			return now.Add(d), true
		}
		next := lastRun.Add(d)
		if !next.After(now) {
			return now, true
		}
		return next, true
	case TriggerCron:
		sched, err := ParseCron(t.Expr)
		if err != nil {
			return time.Time{}, false
		}
		ref := now
		if t.TZ != "" {
			if loc, err := time.LoadLocation(t.TZ); err == nil {
				ref = ref.In(loc)
			}
		}
		return sched.Next(ref)
	case TriggerOnce:
		ts, err := ParseTimestamp(t.At)
		if err != nil {
			return time.Time{}, false
		}
		if !lastRun.IsZero() && !lastRun.Before(ts) {
			return time.Time{}, false
		}
		return ts, true
	default:
		return time.Time{}, false
	}
}

// NextScheduledFire computes the earliest upcoming scheduled trigger across triggers.
func NextScheduledFire(triggers []Trigger, now, lastRun time.Time) (time.Time, bool) {
	var best time.Time
	found := false
	for _, tr := range triggers {
		next, ok := tr.NextFire(now, lastRun)
		if !ok {
			continue
		}
		if !found || next.Before(best) {
			best = next
			found = true
		}
	}
	return best, found
}

// FormatTriggers returns a compact human-readable description of triggers.
func FormatTriggers(triggers []Trigger) string {
	if len(triggers) == 0 {
		return "Manual"
	}
	parts := make([]string, 0, len(triggers))
	for _, tr := range triggers {
		switch tr.Kind {
		case TriggerManual:
			parts = append(parts, "Manual")
		case TriggerInterval:
			parts = append(parts, "Every "+tr.Every)
		case TriggerCron:
			parts = append(parts, "Cron "+tr.Expr)
		case TriggerOnce:
			if ts, err := ParseTimestamp(tr.At); err == nil {
				parts = append(parts, "Once "+ts.Local().Format("2006-01-02 15:04"))
			} else {
				parts = append(parts, "Once "+tr.At)
			}
		case TriggerEvent:
			parts = append(parts, fmt.Sprintf("On %s", strings.Join(tr.On, ", ")))
		}
	}
	return strings.Join(parts, " · ")
}

// ParseScheduleSpec parses a shorthand schedule string ("manual", "every:30m",
// "cron:0 9 * * 1-5", or "once:2026-12-15 09:00") into a Trigger.
func ParseScheduleSpec(spec string) (Trigger, error) {
	s := strings.TrimSpace(spec)
	if s == "" || strings.EqualFold(s, TriggerManual) {
		return Trigger{Kind: TriggerManual}, nil
	}
	if v, ok := strings.CutPrefix(s, "every:"); ok {
		tr := Trigger{Kind: TriggerInterval, Every: strings.TrimSpace(v)}
		return tr, tr.Validate()
	}
	if v, ok := strings.CutPrefix(s, "cron:"); ok {
		tr := Trigger{Kind: TriggerCron, Expr: strings.TrimSpace(v)}
		return tr, tr.Validate()
	}
	if v, ok := strings.CutPrefix(s, "once:"); ok {
		tr := Trigger{Kind: TriggerOnce, At: strings.TrimSpace(v)}
		return tr, tr.Validate()
	}
	if _, err := time.ParseDuration(s); err == nil {
		tr := Trigger{Kind: TriggerInterval, Every: s}
		return tr, tr.Validate()
	}
	if _, err := ParseCron(s); err == nil {
		tr := Trigger{Kind: TriggerCron, Expr: s}
		return tr, tr.Validate()
	}
	if _, err := ParseTimestamp(s); err == nil {
		tr := Trigger{Kind: TriggerOnce, At: s}
		return tr, tr.Validate()
	}
	return Trigger{}, errfmt.Errorf("unrecognized schedule %q: use manual, a duration (30m), cron expression, or timestamp", spec)
}

// ParseQuietHours parses "HH:MM-HH:MM" (24h local). Empty is valid (off).
func ParseQuietHours(spec string) (startMin, endMin int, err error) {
	s := strings.TrimSpace(spec)
	if s == "" {
		return 0, 0, nil
	}
	a, b, ok := strings.Cut(s, "-")
	if !ok {
		return 0, 0, errfmt.Errorf("invalid quiet_hours %q: want HH:MM-HH:MM", spec)
	}
	parse := func(x string) (int, error) {
		x = strings.TrimSpace(x)
		parts := strings.Split(x, ":")
		if len(parts) != 2 || len(parts[0]) != 2 || len(parts[1]) != 2 {
			return 0, errfmt.Errorf("invalid quiet_hours %q: want HH:MM-HH:MM", spec)
		}
		h, e1 := strconv.Atoi(parts[0])
		m, e2 := strconv.Atoi(parts[1])
		if e1 != nil || e2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
			return 0, errfmt.Errorf("invalid quiet_hours %q: want HH:MM-HH:MM", spec)
		}
		return h*60 + m, nil
	}
	startMin, err = parse(a)
	if err != nil {
		return 0, 0, err
	}
	endMin, err = parse(b)
	if err != nil {
		return 0, 0, err
	}
	return startMin, endMin, nil
}

// InQuietHours reports whether t is inside spec. Invalid spec -> false.
// start==end means all day. Ranges wrapping midnight (22:00-07:00) cover both sides.
func InQuietHours(t time.Time, spec string) bool {
	if strings.TrimSpace(spec) == "" {
		return false
	}
	start, end, err := ParseQuietHours(spec)
	if err != nil {
		return false
	}
	if start == end {
		return true
	}
	cur := t.Hour()*60 + t.Minute()
	if start < end {
		return cur >= start && cur < end
	}
	return cur >= start || cur < end
}
