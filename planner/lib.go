package planner

// Pure helpers: Jalali dates, formatting, constants, recurrence, schedule conflicts, SVG charts.

import (
	"fmt"
	"html"
	"html/template"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // embedded zone database: time zones work on Android/Windows too
)

var digitsFa = strings.NewReplacer("0", "۰", "1", "۱", "2", "۲", "3", "۳", "4", "۴", "5", "۵", "6", "۶", "7", "۷", "8", "۸", "9", "۹")
var digitsToLatin = strings.NewReplacer("۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4", "۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9",
	"٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4", "٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9")

// ToLatinDigits converts Persian/Arabic-Indic digits to 0-9.
func ToLatinDigits(s string) string { return digitsToLatin.Replace(s) }

var Months = []string{"فروردین", "اردیبهشت", "خرداد", "تیر", "مرداد", "شهریور",
												"مهر", "آبان", "آذر", "دی", "بهمن", "اسفند"}
var Weekdays = []string{"شنبه", "یکشنبه", "دوشنبه", "سه‌شنبه", "چهارشنبه", "پنجشنبه", "جمعه"} // Saturday first

// Fa prints any value with Persian digits.
func Fa(v any) string { return digitsFa.Replace(toStr(v)) }

// ----------------------------------------------------------------------------- Jalali
func floorDiv(a, b int) int {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func floorMod(a, b int) int { return a - floorDiv(a, b)*b }

func G2J(gy, gm, gd int) (int, int, int) {
	gdm := []int{0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334}
	gy2 := gy
	if gm > 2 {
		gy2 = gy + 1
	}
	days := 355666 + 365*gy + floorDiv(gy2+3, 4) - floorDiv(gy2+99, 100) + floorDiv(gy2+399, 400) + gd + gdm[gm-1]
	jy := -1595 + 33*floorDiv(days, 12053)
	days = floorMod(days, 12053)
	jy += 4 * floorDiv(days, 1461)
	days = floorMod(days, 1461)
	if days > 365 {
		jy += floorDiv(days-1, 365)
		days = floorMod(days-1, 365)
	}
	var jm, jd int
	if days < 186 {
		jm = 1 + days/31
		jd = 1 + days%31
	} else {
		jm = 7 + (days-186)/30
		jd = 1 + (days-186)%30
	}
	return jy, jm, jd
}

func J2G(jy, jm, jd int) (int, int, int) {
	jy += 1595
	var mo int
	if jm < 7 {
		mo = (jm - 1) * 31
	} else {
		mo = (jm-7)*30 + 186
	}
	days := -355668 + 365*jy + floorDiv(jy, 33)*8 + floorDiv(floorMod(jy, 33)+3, 4) + jd + mo
	gy := 400 * floorDiv(days, 146097)
	days = floorMod(days, 146097)
	if days > 36524 {
		days--
		gy += 100 * floorDiv(days, 36524)
		days = floorMod(days, 36524)
		if days >= 365 {
			days++
		}
	}
	gy += 4 * floorDiv(days, 1461)
	days = floorMod(days, 1461)
	if days > 365 {
		gy += floorDiv(days-1, 365)
		days = floorMod(days-1, 365)
	}
	gd := days + 1
	leap := (gy%4 == 0 && gy%100 != 0) || gy%400 == 0
	feb := 28
	if leap {
		feb = 29
	}
	sal := []int{0, 31, feb, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
	gm := 0
	for gm < 13 && gd > sal[gm] {
		gd -= sal[gm]
		gm++
	}
	return gy, gm, gd
}

func MonthLength(jy, jm int) int {
	if jm <= 6 {
		return 31
	}
	if jm <= 11 {
		return 30
	}
	gy, gm, gd := J2G(jy, 12, 30)
	a, b, c := G2J(gy, gm, gd)
	if a == jy && b == 12 && c == 30 {
		return 30
	}
	return 29
}

// FromISO converts "2026-11-24" to Jalali (year, month, day).
func FromISO(iso string) (int, int, int) {
	p := strings.Split(iso, "-")
	if len(p) != 3 {
		return 0, 1, 1
	}
	y, _ := strconv.Atoi(p[0])
	m, _ := strconv.Atoi(p[1])
	d, _ := strconv.Atoi(p[2])
	if m < 1 || m > 12 {
		return 0, 1, 1
	}
	return G2J(y, m, d)
}

func ToISO(jy, jm, jd int) string {
	y, m, d := J2G(jy, jm, jd)
	return fmt.Sprintf("%04d-%02d-%02d", y, m, d)
}

// ----------------------------------------------------------------------------- formatting
func Jdate(iso string) string {
	if iso == "" {
		return ""
	}
	y, m, d := FromISO(iso)
	return Fa(fmt.Sprintf("%04d/%02d/%02d", y, m, d))
}

// Jdatetime formats "YYYY-MM-DD HH:MM:SS" as a Jalali date and HH:MM.
func Jdatetime(ts string) string {
	if ts == "" {
		return ""
	}
	if len(ts) < 16 {
		return Jdate(ts[:min(10, len(ts))])
	}
	return Jdate(ts[:10]) + " " + Fa(ts[11:16])
}

var jalaliRe = regexp.MustCompile(`^(\d{4})[/\-.](\d{1,2})[/\-.](\d{1,2})$`)

// ParseJalali: "۱۴۰۵/۰۸/۱۵" -> ISO date; "" -> ("", nil); garbage -> error.
func ParseJalali(text string) (string, error) {
	text = ToLatinDigits(strings.TrimSpace(text))
	if text == "" {
		return "", nil
	}
	m := jalaliRe.FindStringSubmatch(text)
	if m == nil {
		return "", fmt.Errorf("bad date")
	}
	jy, _ := strconv.Atoi(m[1])
	jm, _ := strconv.Atoi(m[2])
	jd, _ := strconv.Atoi(m[3])
	if jy < 1300 || jy > 1600 || jm < 1 || jm > 12 || jd < 1 || jd > MonthLength(jy, jm) {
		return "", fmt.Errorf("bad date")
	}
	return ToISO(jy, jm, jd), nil
}

// LoadLoc returns the zone for a name from Settings ("" or unknown -> nil = server local).
func LoadLoc(name string) *time.Location {
	if name == "" {
		return nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil
	}
	return loc
}

// Now returns the current local time (naive wall clock in the user's zone).
func (s *Store) Now() time.Time {
	if s != nil && s.Loc != nil {
		return time.Now().In(s.Loc)
	}
	return time.Now()
}

// Today is the current date as ISO text in the user's zone.
func (s *Store) Today() string { return s.Now().Format("2006-01-02") }

// Stamp is the current "YYYY-MM-DD HH:MM:SS" in the user's zone.
func (s *Store) Stamp() string { return s.Now().Format("2006-01-02 15:04:05") }

// Money prints n with Persian digits, ٬ thousands separators and the Toman suffix.
func Money(n any) string {
	v := toInt(n)
	neg := v < 0
	if neg {
		v = -v
	}
	s := strconv.Itoa(v)
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	out := Fa(strings.Join(parts, "٬")) + " تومان"
	if neg {
		out = "-" + out
	}
	return out
}

// Clock formats "HH:MM" as 24h or 12h ("12").
func Clock(hhmm string, format string) string {
	if hhmm == "" {
		return ""
	}
	if format == "12" && len(hhmm) >= 5 {
		h, _ := strconv.Atoi(hhmm[:2])
		suffix := "ق.ظ"
		if h >= 12 {
			suffix = "ب.ظ"
		}
		h = h % 12
		if h == 0 {
			h = 12
		}
		return Fa(fmt.Sprintf("%d:%s", h, hhmm[3:5])) + " " + suffix
	}
	if len(hhmm) > 5 {
		hhmm = hhmm[:5]
	}
	return Fa(hhmm)
}

func Duration(minutes any) string {
	m := toInt(minutes)
	if m <= 0 {
		return ""
	}
	h, mm := m/60, m%60
	out := ""
	if h > 0 {
		out += fmt.Sprintf("%d ساعت", h)
	}
	if h > 0 && mm > 0 {
		out += " و "
	}
	if mm > 0 {
		out += fmt.Sprintf("%d دقیقه", mm)
	}
	return Fa(out)
}

// ----------------------------------------------------------------------------- constants
type KV struct{ Key, Label string }

type Prio struct {
	N                            int
	Code, Label, En, Color, Desc string
}

type Status struct{ Key, Label, En, Color string }

var CategoryDefaults = []map[string]string{
	{"name": "شخصی", "icon": "🧑", "color": "#22d3ee", "description": "فعالیت‌های شخصی"},
	{"name": "تحصیل و آموزش", "icon": "🎓", "color": "#6366f1", "description": "درس، دوره و یادگیری"},
	{"name": "شغل و کسب‌وکار", "icon": "💼", "color": "#3b82f6", "description": "کار، پروژه و جلسه"},
	{"name": "سلامت و ورزش", "icon": "💪", "color": "#34d399", "description": "ورزش، تغذیه و سلامت"},
	{"name": "روابط اجتماعی", "icon": "🤝", "color": "#a78bfa", "description": "خانواده، دوستان و مناسبت‌ها"},
	{"name": "خانه و مسئولیت‌ها", "icon": "🏠", "color": "#0ea5e9", "description": "کارهای خانه و مسئولیت‌ها"},
	{"name": "امور مالی و اداری", "icon": "🧾", "color": "#f59e0b", "description": "پرداخت‌ها و کارهای اداری"},
	{"name": "تفریح و سرگرمی", "icon": "🎮", "color": "#ec4899", "description": "استراحت و سرگرمی"},
}

var Icons = []string{"🧑", "🎓", "💼", "💪", "🤝", "🏠", "🧾", "🎮", "📚", "✈️", "🛒", "🎨", "🎵", "🍎", "🚗", "🐾", "💡", "🧘", "📞", "⭐", "🔧", "🌱", "💰", "📌"}
var Colors = []string{"#3b82f6", "#22d3ee", "#6366f1", "#06b6d4", "#0ea5e9", "#8b5cf6", "#14b8a6", "#34d399", "#f59e0b", "#fb923c", "#ec4899", "#ff6b81"}

// Priorities in order P1..P4.
var Priorities = []Prio{
	{1, "P1", "بحرانی", "Critical", "#ff6b81", "بسیار مهم و فوری"},
	{2, "P2", "بالا", "High", "#fb923c", "مهم و با ارزش بالا"},
	{3, "P3", "معمولی", "Normal", "#3b82f6", "معمولی و قابل برنامه‌ریزی"},
	{4, "P4", "کم", "Low", "#94a3b8", "کم‌اهمیت و قابل انتقال"},
}

// PriorityOf returns the priority for 1..4 (anything else -> P3, like the original).
func PriorityOf(p int) Prio {
	if p >= 1 && p <= 4 {
		return Priorities[p-1]
	}
	return Priorities[2]
}

func ValidPriority(p int) bool { return p >= 1 && p <= 4 }

var Statuses = []Status{
	{"todo", "انجام‌نشده", "To Do", "#94a3b8"},
	{"in_progress", "در حال انجام", "In Progress", "#3b82f6"},
	{"completed", "تکمیل‌شده", "Completed", "#34d399"},
	{"cancelled", "لغوشده", "Cancelled", "#f87171"},
}

// StatusOf returns the status by key (unknown -> todo).
func StatusOf(key string) Status {
	for _, s := range Statuses {
		if s.Key == key {
			return s
		}
	}
	return Statuses[0]
}

func ValidStatus(key string) bool {
	for _, s := range Statuses {
		if s.Key == key {
			return true
		}
	}
	return false
}

var OpenStatuses = []string{"todo", "in_progress"}

func IsOpen(status string) bool { return status == "todo" || status == "in_progress" }

var RepeatTypes = []KV{
	{"none", "بدون تکرار"}, {"daily", "روزانه"}, {"weekly", "هفتگی"}, {"monthly", "ماهانه"},
	{"yearly", "سالانه"}, {"weekdays", "روزهای انتخابی هفته"}, {"interval", "هر چند روز یک‌بار"},
}

func ValidRepeat(key string) bool {
	for _, r := range RepeatTypes {
		if r.Key == key {
			return true
		}
	}
	return false
}

var hexRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func ValidColor(c string) bool { return hexRe.MatchString(c) }

// ----------------------------------------------------------------------------- recurrence

// ParseDays turns "0,2,5" or a list of strings into a sorted unique list of weekday numbers 0..6.
func ParseDays(days any) []int {
	var parts []string
	switch d := days.(type) {
	case []string:
		parts = d
	case []int:
		for _, n := range d {
			parts = append(parts, strconv.Itoa(n))
		}
	case nil:
	default:
		parts = strings.Split(toStr(d), ",")
	}
	seen := map[int]bool{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if n, err := strconv.Atoi(p); err == nil && n >= 0 && n <= 6 && p != "" && p[0] != '+' && p[0] != '-' {
			seen[n] = true
		}
	}
	out := []int{}
	for n := range seen {
		out = append(out, n)
	}
	sort.Ints(out)
	return out
}

func parseISO(iso string) time.Time {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return time.Time{}
	}
	return t
}

// Weekday: Saturday = 0 ... Friday = 6.
func Weekday(iso string) int { return (int(parseISO(iso).Weekday()) + 1) % 7 }

func AddDays(iso string, n int) string { return parseISO(iso).AddDate(0, 0, n).Format("2006-01-02") }

// DiffDays is b - a in days.
func DiffDays(a, b string) int {
	return int(math.Round(parseISO(b).Sub(parseISO(a)).Hours() / 24))
}

func AddJalaliMonths(iso string, months int) string {
	jy, jm, jd := FromISO(iso)
	total := jy*12 + (jm - 1) + months
	ny, nm := floorDiv(total, 12), floorMod(total, 12)+1
	return ToISO(ny, nm, min(jd, MonthLength(ny, nm)))
}

// NextOccurrence returns the next date of a recurring task, or "" when there is none.
func NextOccurrence(from, rtype string, every int, days []int) string {
	if every < 1 {
		every = 1
	}
	if every > 365 {
		every = 365
	}
	switch rtype {
	case "daily", "interval":
		return AddDays(from, every)
	case "weekly":
		return AddDays(from, 7*every)
	case "monthly":
		return AddJalaliMonths(from, every)
	case "yearly":
		return AddJalaliMonths(from, 12*every)
	case "weekdays":
		if len(days) == 0 {
			return ""
		}
		for i := 1; i <= 7; i++ {
			d := AddDays(from, i)
			for _, w := range days {
				if Weekday(d) == w {
					return d
				}
			}
		}
	}
	return ""
}

// ----------------------------------------------------------------------------- schedule
const DefaultMinutes = 30

var timeRe = regexp.MustCompile(`^([01]?\d|2[0-3]):([0-5]\d)$`)

// ParseTime: "9:05" -> "09:05"; "" -> ("", nil); garbage -> error.
func ParseTime(text string) (string, error) {
	text = ToLatinDigits(strings.TrimSpace(text))
	if text == "" {
		return "", nil
	}
	m := timeRe.FindStringSubmatch(text)
	if m == nil {
		return "", fmt.Errorf("bad time")
	}
	h, _ := strconv.Atoi(m[1])
	mi, _ := strconv.Atoi(m[2])
	return fmt.Sprintf("%02d:%02d", h, mi), nil
}

// Minutes converts "HH:MM" to minutes after midnight.
func Minutes(hhmm string) int {
	if len(hhmm) < 5 {
		return 0
	}
	h, _ := strconv.Atoi(hhmm[:2])
	m, _ := strconv.Atoi(hhmm[3:5])
	return h*60 + m
}

func HHMM(mins int) string {
	mins = max(0, min(1439, mins))
	return fmt.Sprintf("%02d:%02d", mins/60, mins%60)
}

// Conflicts returns pairs of open timed tasks (rows with start_time, due_date, duration_min, status, id) that overlap.
func Conflicts(tasks []Row) [][2]Row {
	var timed []Row
	for _, t := range tasks {
		if t.S("start_time") != "" && IsOpen(t.S("status")) {
			timed = append(timed, t)
		}
	}
	sort.SliceStable(timed, func(i, j int) bool {
		a, b := timed[i], timed[j]
		if a.S("due_date") != b.S("due_date") {
			return a.S("due_date") < b.S("due_date")
		}
		return a.S("start_time") < b.S("start_time")
	})
	var pairs [][2]Row
	n := len(timed)
	for i := 0; i < n; i++ {
		d := timed[i].I("duration_min")
		if d == 0 {
			d = DefaultMinutes
		}
		aEnd := Minutes(timed[i].S("start_time")) + d
		for j := i + 1; j < n; j++ {
			if timed[j].S("due_date") != timed[i].S("due_date") {
				break
			}
			if Minutes(timed[j].S("start_time")) >= aEnd {
				break
			}
			pairs = append(pairs, [2]Row{timed[i], timed[j]})
		}
	}
	return pairs
}

func ConflictIDs(pairs [][2]Row) map[int]bool {
	ids := map[int]bool{}
	for _, p := range pairs {
		ids[p[0].I("id")] = true
		ids[p[1].I("id")] = true
	}
	return ids
}

// ----------------------------------------------------------------------------- charts (SVG, no JS)
func esc(s string) string { return html.EscapeString(s) }

func numStr(x float64) string {
	x = math.Round(x*100) / 100
	if x == math.Trunc(x) {
		return strconv.FormatInt(int64(x), 10)
	}
	return strconv.FormatFloat(x, 'f', -1, 64)
}

func rnd(x float64) int { return int(math.RoundToEven(x)) }

func niceMax(mx float64) int {
	if mx <= 4 {
		return 4
	}
	p := math.Pow(10, math.Floor(math.Log10(mx)))
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if mx <= m*p {
			return int(math.Ceil(m * p))
		}
	}
	return int(math.Ceil(mx))
}

type Series struct {
	Name, Color string
	Values      []float64
}

type Segment struct {
	Label, Color string
	Value        float64
}

const emptyData = `<p class="empty">داده‌ای برای نمایش نیست.</p>`

func ChartBars(labels []string, series []Series, unit string, height int) template.HTML {
	n := len(labels)
	if n == 0 || len(series) == 0 {
		return template.HTML(emptyData)
	}
	if height == 0 {
		height = 200
	}
	w, padL, padB, padT := 640.0, 34.0, 28.0, 10.0
	h := float64(height)
	plotH := h - padB - padT
	mx := 0.0
	for _, s := range series {
		for _, v := range s.Values {
			mx = math.Max(mx, v)
		}
	}
	top := float64(niceMax(mx))
	slot := (w - padL) / float64(n)
	group := float64(len(series))
	bw := math.Max(4, math.Min(26, slot*0.72/group))
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="chart" viewBox="0 0 %d %d" role="img" preserveAspectRatio="xMidYMid meet">`, int(w), height)
	for i := 0; i < 5; i++ {
		y := padT + plotH - plotH*float64(i)/4
		fmt.Fprintf(&b, `<line x1="%s" x2="%d" y1="%s" y2="%s" class="grid-line"/><text x="%s" y="%s" class="axis" text-anchor="end">%s</text>`,
			numStr(padL), int(w), numStr(y), numStr(y), numStr(padL-6), numStr(y+4), Fa(rnd(top*float64(i)/4)))
	}
	for i, label := range labels {
		cx := padL + slot*(float64(i)+0.5)
		for k, s := range series {
			v := 0.0
			if i < len(s.Values) {
				v = s.Values[i]
			}
			hh := 0.0
			if top != 0 {
				hh = plotH * v / top
			}
			x := cx - group*bw/2 + float64(k)*bw
			fmt.Fprintf(&b, `<rect x="%s" y="%s" width="%s" height="%s" rx="3" fill="%s"><title>%s</title></rect>`,
				numStr(x), numStr(padT+plotH-hh), numStr(bw-2), numStr(hh), esc(s.Color),
				esc(s.Name+" · "+label+": "+Fa(rnd(v))+unit))
		}
		fmt.Fprintf(&b, `<text x="%s" y="%d" class="axis" text-anchor="middle">%s</text>`, numStr(cx), height-8, esc(label))
	}
	b.WriteString("</svg>")
	return template.HTML(b.String())
}

func ChartDonut(segments []Segment, center, sub string) template.HTML {
	total := 0.0
	for _, s := range segments {
		total += s.Value
	}
	r := 52.0
	c := 2 * math.Pi * r
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="donut" viewBox="0 0 140 140" role="img"><circle cx="70" cy="70" r="%d" class="donut-bg"/>`, int(r))
	if total > 0 {
		offset := 0.0
		for _, s := range segments {
			ln := c * s.Value / total
			if ln <= 0 {
				continue
			}
			fmt.Fprintf(&b, `<circle cx="70" cy="70" r="%d" fill="none" stroke="%s" stroke-width="16" stroke-dasharray="%s %s" stroke-dashoffset="%s" transform="rotate(-90 70 70)"><title>%s</title></circle>`,
				int(r), esc(s.Color), numStr(ln), numStr(c-ln), numStr(-offset), esc(s.Label+": "+Fa(rnd(s.Value))))
			offset += ln
		}
	}
	y := 76
	if sub != "" {
		y = 70
	}
	fmt.Fprintf(&b, `<text x="70" y="%d" text-anchor="middle" class="donut-num">%s</text>`, y, esc(center))
	if sub != "" {
		fmt.Fprintf(&b, `<text x="70" y="88" text-anchor="middle" class="axis">%s</text>`, esc(sub))
	}
	b.WriteString("</svg>")
	return template.HTML(b.String())
}

func ChartLine(labels []string, values []float64, color, unit string, height int) template.HTML {
	n := len(values)
	if n < 2 {
		return template.HTML(`<p class="empty">داده‌ی کافی نیست.</p>`)
	}
	if height == 0 {
		height = 180
	}
	if color == "" {
		color = "var(--accent)"
	}
	w, padL, padB, padT := 640.0, 34.0, 26.0, 12.0
	h := float64(height)
	plotH := h - padB - padT
	mx := 0.0
	for _, v := range values {
		mx = math.Max(mx, v)
	}
	top := float64(niceMax(mx))
	step := (w - padL - 10) / float64(n-1)
	type pt struct{ x, y float64 }
	pts := make([]pt, n)
	for i, v := range values {
		pts[i] = pt{math.Round((padL+float64(i)*step)*10) / 10, math.Round((padT+plotH-plotH*v/top)*10) / 10}
	}
	var dd []string
	for _, p := range pts {
		dd = append(dd, numStr(p.x)+" "+numStr(p.y))
	}
	d := "M" + strings.Join(dd, " L")
	area := fmt.Sprintf("%s L%s %s L%s %s Z", d, numStr(pts[n-1].x), numStr(padT+plotH), numStr(pts[0].x), numStr(padT+plotH))
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="chart" viewBox="0 0 %d %d" role="img">`, int(w), height)
	for i := 0; i < 5; i++ {
		y := padT + plotH - plotH*float64(i)/4
		fmt.Fprintf(&b, `<line x1="%s" x2="%d" y1="%s" y2="%s" class="grid-line"/><text x="%s" y="%s" class="axis" text-anchor="end">%s</text>`,
			numStr(padL), int(w), numStr(y), numStr(y), numStr(padL-6), numStr(y+4), Fa(rnd(top*float64(i)/4)))
	}
	fmt.Fprintf(&b, `<path d="%s" fill="%s" opacity=".14"/><path d="%s" fill="none" stroke="%s" stroke-width="2.5" stroke-linejoin="round" stroke-linecap="round"/>`,
		area, esc(color), d, esc(color))
	for i, p := range pts {
		lb := ""
		if i < len(labels) {
			lb = labels[i]
		}
		fmt.Fprintf(&b, `<circle cx="%s" cy="%s" r="3.5" fill="%s"><title>%s</title></circle>`, numStr(p.x), numStr(p.y), esc(color), esc(lb+": "+Fa(rnd(values[i]))+unit))
		if n <= 8 || i%2 == 0 {
			fmt.Fprintf(&b, `<text x="%s" y="%d" class="axis" text-anchor="middle">%s</text>`, numStr(p.x), height-7, esc(lb))
		}
	}
	b.WriteString("</svg>")
	return template.HTML(b.String())
}
