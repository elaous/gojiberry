package i18n

import (
	"math"
	"strconv"
	"strings"
	"time"
)

type numberFormat struct {
	decimal, group string
	minGroup       int
}

var numberFormats = map[string]numberFormat{
	"en": {".", ",", 4},
	"de": {",", ".", 4},
	"fr": {",", " ", 4}, // a narrow no-break space
	"es": {",", ".", 5}, // Spanish writes 1234 but 12.345
	"pt": {",", ".", 4},
}

func formatFor(lang string) numberFormat {
	if f, ok := numberFormats[base(normalize(lang))]; ok {
		return f
	}
	return numberFormats["en"]
}

func Number(lang string, n float64, decimals int) string {
	f := formatFor(lang)
	if decimals < 0 {
		decimals = 0
	}
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	s := strconv.FormatFloat(math.Abs(n), 'f', decimals, 64)
	whole, frac, _ := strings.Cut(s, ".")
	out := grouped(whole, f)
	if frac != "" {
		out += f.decimal + frac
	}
	if n < 0 && strings.Trim(out, "0., ") != "" {
		out = "-" + out
	}
	return out
}

func grouped(whole string, f numberFormat) string {
	if len(whole) < f.minGroup {
		return whole
	}
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteString(f.group)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Money writes an amount given in hundredths of the ISO 4217 currency code.
// Currencies without two decimals are not supported.
func Money(lang, code string, cents int64) string {
	lang = normalize(lang)
	if _, ok := numberFormats[base(lang)]; !ok {
		lang = "en"
	}
	code = strings.ToUpper(code)
	f := formatFor(lang)
	u, sign := uint64(cents), ""
	if cents < 0 {
		u, sign = -u, "-"
	}
	n := grouped(strconv.FormatUint(u/100, 10), f) + f.decimal + two(int(u%100))
	symbol := currencySymbol(lang, code)
	const nbsp = "\u00a0"
	switch base(lang) {
	case "de", "fr", "es":
		return sign + n + nbsp + symbol
	case "en":
		if symbol != code {
			return sign + symbol + n
		}
	}
	return sign + symbol + nbsp + n
}

func currencySymbol(lang, code string) string {
	switch code {
	case "BRL":
		if base(lang) != "es" {
			return "R$"
		}
	case "EUR":
		return "€"
	case "USD":
		switch {
		case lang == "en" || lang == "en-us" || base(lang) == "de":
			return "$"
		case base(lang) == "fr":
			return "$US"
		}
		return "US$"
	}
	return code
}

func Percent(lang string, ratio float64) string {
	s := Number(lang, ratio*100, 0)
	switch base(normalize(lang)) {
	case "fr":
		return s + " %"
	case "de":
		return s + " %"
	}
	return s + "%"
}

// DateStyle is how much of a date is written.
type DateStyle int

const (
	DateShort  DateStyle = iota // 31/12/2026 (the order of the language)
	DateMedium                  // 31 Dec 2026
	DateLong                    // 31 December 2026
)

var months = map[string][12]string{
	"en": {"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
	"de": {"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"},
	"fr": {"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"},
	"es": {"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"},
	"pt": {"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto", "setembro", "outubro", "novembro", "dezembro"},
}

var shortMonths = map[string][12]string{
	"en": {"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
	"de": {"Jan.", "Feb.", "März", "Apr.", "Mai", "Juni", "Juli", "Aug.", "Sept.", "Okt.", "Nov.", "Dez."},
	"fr": {"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."},
	"es": {"ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sept", "oct", "nov", "dic"},
	"pt": {"jan.", "fev.", "mar.", "abr.", "mai.", "jun.", "jul.", "ago.", "set.", "out.", "nov.", "dez."},
}

func Date(lang string, t time.Time, style DateStyle) string {
	lang = normalize(lang)
	b := base(lang)
	us := lang == "en-us" || lang == "en"
	if _, ok := months[b]; !ok {
		b, us = "en", true // a language without data gets plain English
	}
	d, m, y := t.Day(), int(t.Month())-1, t.Year()
	switch style {
	case DateShort:
		switch {
		case b == "en" && us:
			return two(m+1) + "/" + two(d) + "/" + strconv.Itoa(y)
		case b == "de":
			return two(d) + "." + two(m+1) + "." + strconv.Itoa(y)
		}
		return two(d) + "/" + two(m+1) + "/" + strconv.Itoa(y)
	case DateMedium:
		mn := shortMonths[b][m]
		switch {
		case b == "en" && us:
			return mn + " " + strconv.Itoa(d) + ", " + strconv.Itoa(y)
		case b == "de":
			return strconv.Itoa(d) + ". " + mn + " " + strconv.Itoa(y)
		case b == "pt":
			return strconv.Itoa(d) + " de " + mn + " de " + strconv.Itoa(y)
		}
		return strconv.Itoa(d) + " " + mn + " " + strconv.Itoa(y)
	}
	mn := months[b][m]
	switch {
	case b == "en" && us:
		return mn + " " + strconv.Itoa(d) + ", " + strconv.Itoa(y)
	case b == "de":
		return strconv.Itoa(d) + ". " + mn + " " + strconv.Itoa(y)
	case b == "es" || b == "pt":
		return strconv.Itoa(d) + " de " + mn + " de " + strconv.Itoa(y)
	}
	return strconv.Itoa(d) + " " + mn + " " + strconv.Itoa(y)
}

func Time(lang string, t time.Time) string {
	lang = normalize(lang)
	if lang == "en" || lang == "en-us" {
		h := t.Hour() % 12
		if h == 0 {
			h = 12
		}
		ampm := "AM"
		if t.Hour() >= 12 {
			ampm = "PM"
		}
		return strconv.Itoa(h) + ":" + two(t.Minute()) + " " + ampm
	}
	return two(t.Hour()) + ":" + two(t.Minute())
}

func two(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

func Zone(t time.Time) string {
	_, off := t.Zone()
	if off == 0 {
		return "UTC"
	}
	sign := "+"
	if off < 0 {
		sign, off = "-", -off
	}
	h, m := off/3600, off%3600/60
	if m == 0 {
		return "UTC" + sign + strconv.Itoa(h)
	}
	return "UTC" + sign + strconv.Itoa(h) + ":" + two(m)
}

func DateTime(lang string, t time.Time) string {
	return Date(lang, t, DateMedium) + ", " + Time(lang, t) + " (" + Zone(t) + ")"
}
