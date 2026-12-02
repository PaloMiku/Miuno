/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package systemqueue

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// cronField is the set of the values of one field of a cron pattern.
type cronField struct {
	// values holds the values that match, and any tells whether the field is
	// the star, which matches every value of it.
	values [64]bool
	any    bool
}

// has reports whether the value matches the field.
func (f cronField) has(value int) bool {
	if value < 0 || value >= len(f.values) {
		return false
	}
	return f.values[value]
}

// cronSchedule is a parsed cron pattern of five fields.
type cronSchedule struct {
	minute cronField
	hour   cronField
	day    cronField
	month  cronField
	week   cronField
}

// nextRun returns the first moment after the given one that matches the
// pattern.
//
// The pattern has the five fields of cron: minute, hour, day of the month,
// month and day of the week. The day of the week is 0 for Sunday and 7 is
// taken as Sunday as well. A field holds a star, a number, a range, a step
// after a star or a range, or a list separated by commas.
//
// The moment is local to the instance, as it is for the upstream backend.
func nextRun(pattern string, after time.Time) (time.Time, error) {
	schedule, err := parseCron(pattern)
	if err != nil {
		return time.Time{}, err
	}

	moment := after.Truncate(time.Minute).Add(time.Minute)
	// Five years of minutes is far past the longest gap of the patterns of
	// the queue, and it ends a pattern that no date ever matches rather than
	// waiting for the process to end.
	limit := moment.AddDate(5, 0, 0)

	for moment.Before(limit) {
		if schedule.matches(moment) {
			return moment, nil
		}
		moment = moment.Add(time.Minute)
	}

	return time.Time{}, fmt.Errorf("no moment within five years matches %q", pattern)
}

// matches reports whether the moment matches the schedule.
func (s cronSchedule) matches(moment time.Time) bool {
	if !s.minute.has(moment.Minute()) || !s.hour.has(moment.Hour()) ||
		!s.month.has(int(moment.Month())) {
		return false
	}

	dayOfMonth := s.day.has(moment.Day())
	dayOfWeek := s.week.has(int(moment.Weekday()))

	// The rule of cron: when both days are restricted, a moment that
	// matches either of them is a match. When one of them is the star, the
	// other one decides.
	switch {
	case s.day.any && s.week.any:
		return true
	case s.day.any:
		return dayOfWeek
	case s.week.any:
		return dayOfMonth
	default:
		return dayOfMonth || dayOfWeek
	}
}

// parseCron parses the five fields of a cron pattern.
func parseCron(pattern string) (cronSchedule, error) {
	fields := strings.Fields(pattern)
	if len(fields) != 5 {
		return cronSchedule{}, fmt.Errorf("%q holds %d fields, want five", pattern, len(fields))
	}

	minute, err := parseCronField(fields[0], 0, 59)
	if err != nil {
		return cronSchedule{}, fmt.Errorf("minute: %w", err)
	}
	hour, err := parseCronField(fields[1], 0, 23)
	if err != nil {
		return cronSchedule{}, fmt.Errorf("hour: %w", err)
	}
	day, err := parseCronField(fields[2], 1, 31)
	if err != nil {
		return cronSchedule{}, fmt.Errorf("day of the month: %w", err)
	}
	month, err := parseCronField(fields[3], 1, 12)
	if err != nil {
		return cronSchedule{}, fmt.Errorf("month: %w", err)
	}
	week, err := parseCronField(fields[4], 0, 7)
	if err != nil {
		return cronSchedule{}, fmt.Errorf("day of the week: %w", err)
	}

	// The seventh day of the week is the first one, the way cron reads it.
	if week.values[7] {
		week.values[0] = true
		week.values[7] = false
	}

	return cronSchedule{
		minute: minute,
		hour:   hour,
		day:    day,
		month:  month,
		week:   week,
	}, nil
}

// parseCronField parses one field of a cron pattern.
func parseCronField(field string, minimum, maximum int) (cronField, error) {
	out := cronField{any: field == "*"}

	for _, part := range strings.Split(field, ",") {
		step := 1
		if index := strings.IndexByte(part, '/'); index >= 0 {
			value, err := strconv.Atoi(part[index+1:])
			if err != nil || value <= 0 {
				return cronField{}, fmt.Errorf("%q is not a step", part)
			}
			step = value
			part = part[:index]
		}

		first, last := minimum, maximum
		switch {
		case part == "*":
		case strings.Contains(part, "-"):
			index := strings.IndexByte(part, '-')
			var err error
			first, err = strconv.Atoi(part[:index])
			if err != nil {
				return cronField{}, fmt.Errorf("%q is not a range", part)
			}
			last, err = strconv.Atoi(part[index+1:])
			if err != nil {
				return cronField{}, fmt.Errorf("%q is not a range", part)
			}
		default:
			value, err := strconv.Atoi(part)
			if err != nil {
				return cronField{}, fmt.Errorf("%q is not a number", part)
			}
			first, last = value, value
		}

		if first < minimum || last > maximum || first > last {
			return cronField{}, fmt.Errorf("%q is outside %d-%d", part, minimum, maximum)
		}

		for value := first; value <= last; value += step {
			out.values[value] = true
		}
	}

	return out, nil
}
