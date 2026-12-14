// Package schedule validates recurrence rules and calculates the next calendar date.
package schedule

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

const DateFormat = "20060102"

func parseList(s string, min, max int, negative bool) (map[int]bool, error) {
	values := make(map[int]bool)
	for _, part := range strings.Split(s, ",") {
		n, err := strconv.Atoi(part)
		if err != nil || (n < min || n > max) && !(negative && (n == -1 || n == -2)) {
			return nil, fmt.Errorf("недопустимое значение правила: %q", part)
		}
		values[n] = true
	}
	return values, nil
}

// NextDate always advances past dstart and returns a date strictly after now.
// Calendar arithmetic deliberately normalizes February 29 to March 1 in a common year.
func NextDate(now time.Time, dstart, repeat string) (string, error) {
	date, err := time.Parse(DateFormat, dstart)
	if err != nil || len(dstart) != 8 {
		return "", fmt.Errorf("некорректная дата: %q", dstart)
	}
	today, err := time.Parse(DateFormat, now.Format(DateFormat))
	if err != nil {
		return "", err
	}
	parts := strings.Fields(repeat)
	if len(parts) == 0 || len(repeat) > 128 {
		return "", fmt.Errorf("некорректное правило повторения")
	}
	switch parts[0] {
	case "d", "y":
		years, days := 0, 0
		if parts[0] == "y" {
			if len(parts) != 1 {
				return "", fmt.Errorf("правило y не принимает параметры")
			}
			years = 1
		} else {
			if len(parts) != 2 {
				return "", fmt.Errorf("укажите интервал дней")
			}
			days, err = strconv.Atoi(parts[1])
			if err != nil || days < 1 || days > 400 {
				return "", fmt.Errorf("интервал должен быть от 1 до 400 дней")
			}
		}
		for {
			date = date.AddDate(years, 0, days)
			if date.Year() > 9999 {
				return "", fmt.Errorf("дата за пределами поддерживаемого диапазона")
			}
			if date.After(today) {
				return date.Format(DateFormat), nil
			}
		}
	case "w", "m":
		if len(parts) < 2 || len(parts) > 3 || parts[0] == "w" && len(parts) != 2 {
			return "", fmt.Errorf("некорректный формат правила")
		}
		maximum := 31
		if parts[0] == "w" {
			maximum = 7
		}
		days, err := parseList(parts[1], 1, maximum, parts[0] == "m")
		if err != nil {
			return "", err
		}
		months := make(map[int]bool)
		if len(parts) == 3 {
			months, err = parseList(parts[2], 1, 12, false)
			if err != nil {
				return "", err
			}
		}
		// No matching day can be skipped by moving directly to the later lower bound.
		if today.After(date) {
			date = today
		}
		for i := 0; i < 366*8; i++ {
			date = date.AddDate(0, 0, 1)
			if date.Year() > 9999 {
				break
			}
			if parts[0] == "w" {
				weekday := int(date.Weekday())
				if weekday == 0 {
					weekday = 7
				}
				if days[weekday] {
					return date.Format(DateFormat), nil
				}
				continue
			}
			if len(months) > 0 && !months[int(date.Month())] {
				continue
			}
			last := time.Date(date.Year(), date.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
			if days[date.Day()] || days[-1] && date.Day() == last || days[-2] && date.Day() == last-1 {
				return date.Format(DateFormat), nil
			}
		}
		return "", fmt.Errorf("правило не содержит возможной следующей даты")
	default:
		return "", fmt.Errorf("неподдерживаемое правило повторения")
	}
}
