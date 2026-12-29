package editor

import (
	"regexp"
	"strings"
	"time"
)

// dateFormat is one of Helix's increment::date_time formats: the chrono
// format as a Go layout and the regex the whole selection must match.
type dateFormat struct {
	layout          string
	re              *regexp.Regexp
	hasDate, hasTim bool
}

// dateFields maps chrono specifiers to Helix's field regexes and Go's
// layout elements.
var dateFields = map[string]struct{ re, layout, kind string }{
	"Y":  {`\d{4}`, "2006", "date"},
	"m":  {`[0-1]\d`, "01", "date"},
	"d":  {`[0-3]\d`, "02", "date"},
	"a":  {`Sun|Mon|Tue|Wed|Thu|Fri|Sat`, "Mon", "date"},
	"b":  {`Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec`, "Jan", "date"},
	"H":  {`[0-2]\d`, "15", "time"},
	"M":  {`[0-5]\d`, "04", "time"},
	"S":  {`[0-5]\d`, "05", "time"},
	"-I": {`1?\d`, "3", "time"},
	"P":  {`am|pm`, "pm", ""},
	"p":  {`AM|PM`, "PM", ""},
}

var dateFormats = func() []dateFormat {
	var out []dateFormat
	for _, f := range []string{
		"%Y-%m-%d %H:%M:%S", "%Y/%m/%d %H:%M:%S", "%Y-%m-%d %H:%M", "%Y/%m/%d %H:%M",
		"%Y-%m-%d", "%Y/%m/%d", "%a %b %d %Y", "%d-%b-%Y", "%Y %b %d", "%b %d, %Y",
		"%-I:%M:%S %P", "%-I:%M %P", "%-I:%M:%S %p", "%-I:%M %p", "%H:%M:%S", "%H:%M",
	} {
		df := dateFormat{}
		var re, layout strings.Builder
		re.WriteString("^")
		rest := f
		for {
			i := strings.IndexByte(rest, '%')
			if i < 0 {
				break
			}
			re.WriteString(regexp.QuoteMeta(rest[:i]))
			layout.WriteString(rest[:i])
			spec := rest[i+1 : i+2]
			if spec == "-" {
				spec = rest[i+1 : i+3]
			}
			field := dateFields[spec]
			re.WriteString("(" + field.re + ")")
			layout.WriteString(field.layout)
			df.hasDate = df.hasDate || field.kind == "date"
			df.hasTim = df.hasTim || field.kind == "time"
			rest = rest[i+1+len(spec):]
		}
		re.WriteString(regexp.QuoteMeta(rest) + "$")
		layout.WriteString(rest)
		df.layout, df.re = layout.String(), regexp.MustCompile(re.String())
		out = append(out, df)
	}
	return out
}()

// incrementDateTime is Helix's increment::date_time: a selection that is
// exactly a date moves by days, one with a time by minutes; times alone
// wrap around midnight.
func incrementDateTime(s string, amount int64) (string, bool) {
	if s == "" {
		return "", false
	}
	for _, f := range dateFormats {
		if !f.re.MatchString(s) {
			continue
		}
		t, err := time.Parse(f.layout, s)
		// chrono also rejects a weekday that is not the date's, and
		// hour 0 on a 12-hour clock: what does not format back is invalid.
		if err != nil || t.Format(f.layout) != s {
			continue
		}
		switch {
		case f.hasDate && f.hasTim:
			t = t.Add(time.Duration(amount) * time.Minute)
		case f.hasDate:
			t = t.AddDate(0, 0, int(amount))
		default:
			mins := (int64(t.Hour()*60+t.Minute()) + amount) % (24 * 60)
			if mins < 0 {
				mins += 24 * 60
			}
			t = time.Date(0, 1, 1, int(mins/60), int(mins%60), t.Second(), 0, time.UTC)
		}
		return t.Format(f.layout), true
	}
	return "", false
}
