package planner

import (
	"fmt"
	"html/template"
	"strings"
)

var iconPaths = map[string]string{
	"home":     `<path d="M3 11l9-8 9 8"/><path d="M5 10v10h14V10"/><path d="M10 20v-6h4v6"/>`,
	"tasks":    `<path d="M9 6h11M9 12h11M9 18h11"/><path d="M3.5 6l1.5 1.5L7.5 5M3.5 12l1.5 1.5L7.5 11M3.5 18l1.5 1.5L7.5 17"/>`,
	"calendar": `<rect x="3" y="5" width="18" height="16" rx="3"/><path d="M8 3v4M16 3v4M3 10h18"/>`,
	"habit":    `<path d="M21 12a9 9 0 1 1-3-6.7"/><path d="M21 4v5h-5"/><path d="M8.5 12.5l2.5 2.5 4.5-5"/>`,
	"folder":   `<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>`,
	"tag":      `<path d="M3 12V4h8l10 10-8 8z"/><circle cx="7.5" cy="8.5" r="1.3"/>`,
	"chart":    `<path d="M4 20V10M10 20V4M16 20v-7M22 20H2"/>`,
	"wallet":   `<path d="M3 7a2 2 0 0 1 2-2h13v4"/><rect x="3" y="7" width="18" height="13" rx="3"/><circle cx="16.5" cy="13.5" r="1.2"/>`,
	"sparkle":  `<path d="M12 3l1.8 5.2L19 10l-5.2 1.8L12 17l-1.8-5.2L5 10l5.2-1.8z"/><path d="M19 16l.8 2.2L22 19l-2.2.8L19 22l-.8-2.2L16 19l2.2-.8z"/>`,
	"bell":     `<path d="M6 9a6 6 0 0 1 12 0c0 6 2 7 2 7H4s2-1 2-7z"/><path d="M10 20a2 2 0 0 0 4 0"/>`,
	"settings": `<circle cx="12" cy="12" r="3"/><path d="M19 12a7 7 0 0 0-.1-1.2l2-1.5-2-3.4-2.3.9a7 7 0 0 0-2-1.2L14.2 3h-4l-.4 2.6a7 7 0 0 0-2 1.2l-2.3-.9-2 3.4 2 1.5A7 7 0 0 0 5 12c0 .4 0 .8.1 1.2l-2 1.5 2 3.4 2.3-.9a7 7 0 0 0 2 1.2l.4 2.6h4l.4-2.6a7 7 0 0 0 2-1.2l2.3.9 2-3.4-2-1.5c.1-.4.1-.8.1-1.2z"/>`,
	"user":     `<circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/>`,
	"plus":     `<path d="M12 5v14M5 12h14"/>`,
	"menu":     `<path d="M4 7h16M4 12h16M4 17h16"/>`,
	"check":    `<path d="M5 12.5l4.5 4.5L19 7.5"/>`,
	"edit":     `<path d="M4 20h4L19 9l-4-4L4 16z"/><path d="M13.5 6.5l4 4"/>`,
	"trash":    `<path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v6M14 11v6"/>`,
	"clock":    `<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>`,
	"alert":    `<path d="M12 3l10 18H2z"/><path d="M12 10v5M12 18v.5"/>`,
	"logout":   `<path d="M10 4H5v16h5"/><path d="M15 8l4 4-4 4M19 12H9"/>`,
	"repeat":   `<path d="M17 3l3 3-3 3"/><path d="M4 11V9a3 3 0 0 1 3-3h13"/><path d="M7 21l-3-3 3-3"/><path d="M20 13v2a3 3 0 0 1-3 3H4"/>`,
}

func asInt(v any) int { return toInt(v) }

// funcMap lists every helper available in templates.
func (a *App) funcMap() template.FuncMap {
	return template.FuncMap{
		"icon": func(name string, size ...int) template.HTML {
			sz := 20
			if len(size) > 0 {
				sz = size[0]
			}
			return template.HTML(fmt.Sprintf(`<svg class="ico" viewBox="0 0 24 24" width="%d" height="%d" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">%s</svg>`, sz, sz, iconPaths[name]))
		},
		"asset": func(p string) string {
			if v, ok := a.assets[p]; ok {
				return "/static/" + p + "?v=" + v
			}
			return "/static/" + p
		},
		"url":       func(path string, kv ...any) string { return URL(path, kv...) },
		"fa":        func(v any) string { return Fa(v) },
		"jdate":     func(v any) string { return Jdate(toStr(v)) },
		"jdatetime": func(v any) string { return Jdatetime(toStr(v)) },
		"money":     func(v any) string { return Money(v) },
		"clock":     func(v any, f any) string { return Clock(toStr(v), toStr(f)) },
		"duration":  func(v any) string { return Duration(v) },
		"str":       func(v any) string { return toStr(v) },
		"int":       func(v any) int { return toInt(v) },
		"float":     func(v any) float64 { return toFloat(v) },
		"add":       func(x, y any) int { return toInt(x) + toInt(y) },
		"sub":       func(x, y any) int { return toInt(x) - toInt(y) },
		"mul":       func(x, y any) int { return toInt(x) * toInt(y) },
		"div": func(x, y any) int {
			if toInt(y) == 0 {
				return 0
			}
			return toInt(x) / toInt(y)
		},
		"mod": func(x, y any) int {
			if toInt(y) == 0 {
				return 0
			}
			return toInt(x) % toInt(y)
		},
		"min": func(x, y any) int { return min(toInt(x), toInt(y)) },
		"max": func(x, y any) int { return max(toInt(x), toInt(y)) },
		"seq": func(from, to any) []int {
			var out []int
			for i := toInt(from); i <= toInt(to); i++ {
				out = append(out, i)
			}
			return out
		},
		"dict": func(kv ...any) map[string]any {
			m := map[string]any{}
			for i := 0; i+1 < len(kv); i += 2 {
				m[toStr(kv[i])] = kv[i+1]
			}
			return m
		},
		"list":  func(v ...any) []any { return v },
		"upper": strings.ToUpper,
		"first": func(n int, s any) string {
			r := []rune(toStr(s))
			if len(r) > n {
				r = r[:n]
			}
			return string(r)
		},
		"default": func(d any, v any) any {
			if v == nil || toStr(v) == "" {
				return d
			}
			return v
		},
		"contains": func(s, sub any) bool { return strings.Contains(toStr(s), toStr(sub)) },
		"in": func(x any, list ...any) bool {
			for _, l := range list {
				if toStr(l) == toStr(x) {
					return true
				}
			}
			return false
		},
		"safe":        func(s string) template.HTML { return template.HTML(s) },
		"safeAttr":    func(s string) template.HTMLAttr { return template.HTMLAttr(s) },
		"join":        strings.Join,
		"prio":        func(p any) Prio { return PriorityOf(toInt(p)) },
		"status":      func(k any) Status { return StatusOf(toStr(k)) },
		"priorities":  func() []Prio { return Priorities },
		"statuses":    func() []Status { return Statuses },
		"repeatTypes": func() []KV { return RepeatTypes },
		"repeatLabel": func(k any) string {
			for _, r := range RepeatTypes {
				if r.Key == toStr(k) {
					return r.Label
				}
			}
			return ""
		},
		"icons":       func() []string { return Icons },
		"colors":      func() []string { return Colors },
		"months":      func() []string { return Months },
		"weekdays":    func() []string { return Weekdays },
		"reminders":   func() []ReminderOpt { return Reminders },
		"commonZones": func() []string { return CommonZones },
		"activityLabel": func(k any) string {
			if l, ok := ActivityLabels[toStr(k)]; ok {
				return l
			}
			return toStr(k)
		},
		"jmonthName": func(iso any) string { _, m, _ := FromISO(toStr(iso)); return Months[m-1] },
		"jday":       func(iso any) string { _, _, d := FromISO(toStr(iso)); return Fa(d) },
		"addDays":    func(iso any, n any) string { return AddDays(toStr(iso), toInt(n)) },
		"abs": func(v any) int {
			n := toInt(v)
			if n < 0 {
				return -n
			}
			return n
		},
		"pct": func(a, b any) int {
			if toInt(b) == 0 {
				return 0
			}
			return rnd(float64(toInt(a)) * 100 / float64(toInt(b)))
		},
		"where": func(rows []Row, key, val string) []Row {
			var out []Row
			for _, r := range rows {
				if r.S(key) == val {
					out = append(out, r)
				}
			}
			return out
		},
		"finDonut": func(rows []Row, center, sub string) template.HTML {
			segs := make([]Segment, 0, len(rows))
			for _, r := range rows {
				segs = append(segs, Segment{Label: r.S("name"), Value: r.F("total"), Color: r.S("color")})
			}
			return ChartDonut(segs, center, sub)
		},
		"finTrend": func(trend []map[string]any) template.HTML {
			labels := []string{}
			inc, exp := []float64{}, []float64{}
			for _, t := range trend {
				labels = append(labels, toStr(t["label"]))
				inc = append(inc, float64(toInt(t["income"])/1000))
				exp = append(exp, float64(toInt(t["expense"])/1000))
			}
			return ChartBars(labels, []Series{{Name: "درآمد", Values: inc, Color: "var(--ok)"}, {Name: "هزینه", Values: exp, Color: "var(--danger)"}}, " هزار تومان", 200)
		},
		"delta": func(v any) map[string]any {
			if v == nil {
				return map[string]any{"kind": "new", "abs": 0}
			}
			n := toInt(v)
			switch {
			case n == 0:
				return map[string]any{"kind": "same", "abs": 0}
			case n > 0:
				return map[string]any{"kind": "up", "abs": n}
			}
			return map[string]any{"kind": "down", "abs": -n}
		},
		"maxField": func(rows []Row, key string) int {
			m := 0
			for _, r := range rows {
				m = max(m, r.I(key))
			}
			return m
		},
		"chartBars":  ChartBars,
		"chartDonut": ChartDonut,
		"chartLine":  ChartLine,
		// formOpen renders <form method=post ...> plus the hidden _csrf and next fields. root is the page data ($).
		"formOpen": func(root map[string]any, path string, attrs ...string) template.HTML {
			at := ""
			if len(attrs) > 0 {
				at = " " + attrs[0]
			}
			return template.HTML(fmt.Sprintf(`<form method="post" action="%s"%s><input type="hidden" name="_csrf" value="%s"><input type="hidden" name="next" value="%s">`,
				template.HTMLEscapeString(URL(path)), at, template.HTMLEscapeString(toStr(root["csrf"])), template.HTMLEscapeString(toStr(root["uri"]))))
		},
	}
}
