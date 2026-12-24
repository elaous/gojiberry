package telemetry

import (
	"slices"
	"strings"

	"github.com/elaous/otel-utils/shape"
)

// Format failures: a typed value that could not be read, by shape only.
const (
	Number Name = "number"
	Date   Name = "date"
)

var formatFields = []string{"form"}

const (
	maxFormatPerBatch = 16
	maxFormatPerDay   = 32
)

func (n Name) isFormat() bool { return n == Number || n == Date }

// Format is the event for a value that could not be read; typed is not kept.
func Format(name Name, field, locale, typed string) Event {
	mask := shape.Number(typed)
	if name == Date {
		mask = shape.Date(typed)
	}
	return Event{name, field + "|" + shape.Locale(locale) + "|" + mask}
}

// Field is the field of a format event's value.
func Field(value string) string {
	field, _, _ := strings.Cut(value, "|")
	return field
}

func formatValid(name Name, value string) bool {
	p := strings.Split(value, "|")
	if len(p) != 3 || !slices.Contains(formatFields, p[0]) || shape.Locale(p[1]) != p[1] {
		return false
	}
	if name == Date {
		return shape.ValidDate(p[2])
	}
	return shape.ValidNumber(p[2]) && canonical(p[2])
}

func canonical(mask string) bool {
	layout, other := strings.CutPrefix(mask, "other:")
	if !other {
		return true
	}
	layout = strings.ReplaceAll(layout, "?", "a")
	// non-ASCII digits keep a readable layout in "other"
	return shape.Number(layout) == mask || shape.Number(strings.ReplaceAll(layout, "0", "١")) == mask
}

func formatEntries(m map[Event]int) int {
	n := 0
	for e := range m {
		if e.Name.isFormat() {
			n++
		}
	}
	return n
}

// room reports whether m may take e without passing the cap.
func room(m map[Event]int, e Event, limit int) bool {
	_, known := m[e]
	return known || !e.Name.isFormat() || formatEntries(m) < limit
}
