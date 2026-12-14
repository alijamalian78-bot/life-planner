package planner

// Habits, reminders (notifications), calendar, dashboard, account overview and analytics.
// Port of domain.py lines 497-885.

import (
	"fmt"
	"math"
	"math/rand"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	habitLookback   = 400
	graceMinutes    = 1440
	defaultRemindAt = "09:00"
)

const viewTaskSelect = `SELECT t.*, p.name AS project_name, p.color AS project_color,
                        c.name AS category_name, c.icon AS category_icon, c.color AS category_color
                   FROM tasks t
                   LEFT JOIN projects p ON p.id = t.project_id AND p.user_id = t.user_id
                   LEFT JOIN categories c ON c.id = t.category_id AND c.user_id = t.user_id`

var isoDateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func viewValidISO(s string) bool {
	if !isoDateRe.MatchString(s) {
		return false
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func viewInt(v any, def int) int {
	t := strings.TrimSpace(ToLatinDigits(toStr(v)))
	var n int
	if _, err := fmt.Sscanf(t, "%d", &n); err != nil || t == "" {
		return def
	}
	return n
}

func pyRound(x float64) int { return int(math.RoundToEven(x)) }

func pct(done, total int) int {
	if total == 0 {
		return 0
	}
	return pyRound(float64(done) * 100 / float64(total))
}

// ============================================================================= habits

// HabitGet returns the habit row or *NotFound.
func HabitGet(s *Store, uid, hid int) (Row, error) {
	r := s.One("SELECT * FROM habits WHERE id = ? AND user_id = ?", hid, uid)
	if r == nil {
		return nil, &NotFound{Msg: "این عادت پیدا نشد."}
	}
	return r, nil
}

type habitData struct {
	name, icon, color, days, goalType string
	goalCount                         int
	remind                            any
}

func fget(f map[string]any, k string) string {
	v, ok := f[k]
	if !ok || v == nil {
		return ""
	}
	return toStr(v)
}

func habitClean(f map[string]any) (*habitData, error) {
	name := []rune(strings.TrimSpace(fget(f, "name")))
	if len(name) > 60 {
		name = name[:60]
	}
	n := strings.TrimSpace(string(name))
	if n == "" {
		return nil, NewValidation("name", "نام عادت را وارد کنید.")
	}
	icon := fget(f, "icon")
	okIcon := false
	for _, i := range Icons {
		if i == icon {
			okIcon = true
		}
	}
	if !okIcon {
		icon = "✅"
	}
	color := fget(f, "color")
	if ValidColor(color) {
		color = strings.ToLower(color)
	} else {
		color = "#22d3ee"
	}
	goalType := "daily"
	if fget(f, "goal_type") == "weekly" {
		goalType = "weekly"
	}
	days := ParseDays(f["days"])
	if goalType == "daily" && len(days) == 0 {
		return nil, NewValidation("days", "حداقل یک روز هفته را انتخاب کنید.")
	}
	gc := max(1, min(7, viewInt(f["goal_count"], 1)))
	remind, err := ParseTime(fget(f, "remind_time"))
	if err != nil {
		return nil, NewValidation("remind_time", "ساعت یادآوری معتبر نیست.")
	}
	if len(days) == 0 {
		days = []int{0, 1, 2, 3, 4, 5, 6}
	}
	ds := make([]string, len(days))
	for i, d := range days {
		ds[i] = fmt.Sprint(d)
	}
	var rem any
	if remind != "" {
		rem = remind
	}
	return &habitData{n, icon, color, strings.Join(ds, ","), goalType, gc, rem}, nil
}

// HabitCreate returns the new id. f keys: name icon color goal_type goal_count days ([]string or "0,1") remind_time.
func HabitCreate(s *Store, uid int, f map[string]any) (int, error) {
	d, err := habitClean(f)
	if err != nil {
		return 0, err
	}
	hid := s.Insert("INSERT INTO habits (user_id, name, icon, color, days, goal_type, goal_count, remind_time, created_at) VALUES (?,?,?,?,?,?,?,?,?)",
		uid, d.name, d.icon, d.color, d.days, d.goalType, d.goalCount, d.remind, s.Stamp())
	LogActivity(s, uid, "habit_add", d.name)
	return hid, nil
}

func HabitUpdate(s *Store, uid, hid int, f map[string]any) error {
	if _, err := HabitGet(s, uid, hid); err != nil {
		return err
	}
	d, err := habitClean(f)
	if err != nil {
		return err
	}
	s.Exec("UPDATE habits SET name=?, icon=?, color=?, days=?, goal_type=?, goal_count=?, remind_time=? WHERE id=? AND user_id=?",
		d.name, d.icon, d.color, d.days, d.goalType, d.goalCount, d.remind, hid, uid)
	LogActivity(s, uid, "habit_edit", d.name)
	return nil
}

func HabitDelete(s *Store, uid, hid int) error {
	h, err := HabitGet(s, uid, hid)
	if err != nil {
		return err
	}
	s.Exec("DELETE FROM habits WHERE id = ? AND user_id = ?", hid, uid)
	LogActivity(s, uid, "habit_delete", h.S("name"))
	return nil
}

// HabitToggle flips the log for date d (ISO); returns true when it is now logged.
func HabitToggle(s *Store, uid, hid int, d string) (bool, error) {
	h, err := HabitGet(s, uid, hid)
	if err != nil {
		return false, err
	}
	today := s.Today()
	if !viewValidISO(d) || d > today || d < AddDays(today, -30) {
		return false, NewValidation("date", "این تاریخ قابل ثبت نیست.")
	}
	if s.Val("SELECT 1 FROM habit_logs WHERE user_id = ? AND habit_id = ? AND log_date = ?", uid, hid, d) != nil {
		s.Exec("DELETE FROM habit_logs WHERE user_id = ? AND habit_id = ? AND log_date = ?", uid, hid, d)
		return false, nil
	}
	s.Exec("INSERT OR IGNORE INTO habit_logs (habit_id, user_id, log_date) VALUES (?,?,?)", hid, uid, d)
	LogActivity(s, uid, "habit_log", h.S("name"))
	return true, nil
}

func habitLogs(s *Store, uid int, a, b string) map[int]map[string]bool {
	out := map[int]map[string]bool{}
	for _, r := range s.Q("SELECT habit_id, log_date FROM habit_logs WHERE user_id = ? AND log_date BETWEEN ? AND ?", uid, a, b) {
		id := r.I("habit_id")
		if out[id] == nil {
			out[id] = map[string]bool{}
		}
		out[id][r.S("log_date")] = true
	}
	return out
}

func hasInt(l []int, n int) bool {
	for _, x := range l {
		if x == n {
			return true
		}
	}
	return false
}

func dailyStreak(logged map[string]bool, dayList []int, today string) int {
	streak := 0
	for i := 0; i < habitLookback; i++ {
		d := AddDays(today, -i)
		if !hasInt(dayList, Weekday(d)) {
			continue
		}
		if logged[d] {
			streak++
		} else if i > 0 {
			break
		}
	}
	return streak
}

func weeklyStreak(logged map[string]bool, goal int, weekStart string) int {
	streak := 0
	for w := 0; w < 57; w++ {
		start := AddDays(weekStart, -7*w)
		n := 0
		for i := 0; i < 7; i++ {
			if logged[AddDays(start, i)] {
				n++
			}
		}
		if n >= goal {
			streak++
		} else if w > 0 {
			break
		}
	}
	return streak
}

func adherence(h Row, logged map[string]bool, dayList []int, today, created string) int {
	frm := AddDays(today, -29)
	if created > frm {
		frm = created
	}
	days := max(1, DiffDays(frm, today)+1)
	if h.S("goal_type") == "weekly" {
		done := 0
		for i := 0; i < days; i++ {
			if logged[AddDays(frm, i)] {
				done++
			}
		}
		expected := math.Max(1.0, float64(h.I("goal_count"))*float64(days)/7)
		return int(math.Min(100, float64(pyRound(float64(done)*100/expected))))
	}
	done, expected := 0, 0
	for i := 0; i < days; i++ {
		d := AddDays(frm, i)
		if hasInt(dayList, Weekday(d)) {
			expected++
			if logged[d] {
				done++
			}
		}
	}
	if expected == 0 {
		return 0
	}
	return pyRound(float64(done) * 100 / float64(expected))
}

// decorate adds: day_list []int, done_today bool, strip []map{date,logged,scheduled}, week_count, streak, streak_unit, adherence.
func decorate(h Row, logged map[string]bool, today string) Row {
	dayList := ParseDays(h.S("days"))
	weekly := h.S("goal_type") == "weekly"
	weekStart := AddDays(today, -Weekday(today))
	weekCount := 0
	for i := 0; i < 7; i++ {
		if logged[AddDays(weekStart, i)] {
			weekCount++
		}
	}
	strip := []map[string]any{}
	for i := 6; i >= 0; i-- {
		d := AddDays(today, -i)
		strip = append(strip, map[string]any{"date": d, "logged": logged[d], "scheduled": weekly || hasInt(dayList, Weekday(d))})
	}
	out := Row{}
	for k, v := range h {
		out[k] = v
	}
	out["day_list"] = dayList
	out["done_today"] = logged[today]
	out["strip"] = strip
	out["week_count"] = weekCount
	if weekly {
		out["streak"] = weeklyStreak(logged, h.I("goal_count"), weekStart)
		out["streak_unit"] = "هفته"
	} else {
		out["streak"] = dailyStreak(logged, dayList, today)
		out["streak_unit"] = "روز"
	}
	created := h.S("created_at")
	if len(created) > 10 {
		created = created[:10]
	}
	out["adherence"] = adherence(h, logged, dayList, today, created)
	return out
}

// HabitsOverview returns every habit decorated (see decorate for the extra keys).
func HabitsOverview(s *Store, uid int) []Row {
	today := s.Today()
	logs := habitLogs(s, uid, AddDays(today, -habitLookback), today)
	out := []Row{}
	for _, h := range s.Q("SELECT * FROM habits WHERE user_id = ? ORDER BY id", uid) {
		out = append(out, decorate(h, logs[h.I("id")], today))
	}
	return out
}

// HabitsToday filters HabitsOverview to the habits scheduled today.
func HabitsToday(s *Store, uid int) []Row {
	wd := Weekday(s.Today())
	out := []Row{}
	for _, h := range HabitsOverview(s, uid) {
		if h.S("goal_type") == "weekly" || hasInt(h["day_list"].([]int), wd) {
			out = append(out, h)
		}
	}
	return out
}

// HabitsReport adds done, expected, pct, strip (days entries) per habit over the last `days` days.
func HabitsReport(s *Store, uid, days int) []Row {
	today := s.Today()
	frm := AddDays(today, -(days - 1))
	logs := habitLogs(s, uid, frm, today)
	out := []Row{}
	for _, h := range s.Q("SELECT * FROM habits WHERE user_id = ? ORDER BY id", uid) {
		mine := logs[h.I("id")]
		dayList := ParseDays(h.S("days"))
		strip := []map[string]any{}
		done, expected := 0, 0
		for i := 0; i < days; i++ {
			d := AddDays(frm, i)
			scheduled := true
			if h.S("goal_type") == "daily" {
				scheduled = hasInt(dayList, Weekday(d))
			}
			logged := mine[d]
			strip = append(strip, map[string]any{"date": d, "logged": logged, "scheduled": scheduled})
			if h.S("goal_type") == "daily" && scheduled {
				expected++
				if logged {
					done++
				}
			} else if h.S("goal_type") == "weekly" && logged {
				done++
			}
		}
		if h.S("goal_type") == "weekly" {
			expected = pyRound(float64(h.I("goal_count")) * float64(days) / 7)
		}
		p := 0
		if expected != 0 {
			p = min(100, pyRound(float64(done)*100/float64(expected)))
		}
		h["done"], h["expected"], h["pct"], h["strip"] = done, expected, p, strip
		out = append(out, h)
	}
	return out
}

// ============================================================================= reminders

func noteAdd(s *Store, uid int, kind, title, body, link, ref string) bool {
	return s.Exec("INSERT OR IGNORE INTO notifications (user_id, kind, title, body, link, ref, created_at) VALUES (?,?,?,?,?,?,?)",
		uid, kind, title, body, link, ref, s.Stamp()) > 0
}

// RemindersScan creates due notifications (idempotent through the unique ref) and returns how many were new.
func RemindersScan(s *Store, uid int) int {
	if !SettingEnabled(s, uid, "notify_inapp") {
		return 0
	}
	created := 0
	now := s.Now()
	loc := now.Location()
	today := now.Format("2006-01-02")
	tasks := s.Q(viewTaskSelect+" WHERE t.user_id = ? AND t.status IN ('todo','in_progress') AND t.remind_before IS NOT NULL "+
		"AND t.due_date IS NOT NULL AND t.due_date BETWEEN ? AND ?", uid, AddDays(today, -2), AddDays(today, 3))
	for _, t := range tasks {
		clock := t.S("start_time")
		if clock == "" {
			clock = defaultRemindAt
		}
		at, err := time.ParseInLocation("2006-01-02 15:04", t.S("due_date")+" "+clock, loc)
		if err != nil {
			continue
		}
		fire := at.Unix() - int64(t.I("remind_before"))*60
		nowts := now.Unix()
		if nowts >= fire && nowts <= at.Unix()+graceMinutes*60 {
			when := "امروز"
			if t.S("start_time") != "" {
				when = "ساعت " + Fa(t.S("start_time"))
			}
			late := nowts > at.Unix()
			title, body := "یادآوری: "+t.S("title"), fmt.Sprintf("سررسید: %s %s", Jdate(t.S("due_date")), when)
			if late {
				title, body = "موعد گذشته: "+t.S("title"), "سررسید "+Jdate(t.S("due_date"))+" بود."
			}
			if noteAdd(s, uid, "task", title, body, fmt.Sprintf("tasks/%d/edit", t.I("id")),
				fmt.Sprintf("task:%d:%s:%d", t.I("id"), t.S("due_date"), t.I("remind_before"))) {
				created++
			}
		}
	}
	if SettingEnabled(s, uid, "notify_overdue") {
		if n := CountOpenBefore(s, uid, today); n > 0 {
			if noteAdd(s, uid, "overdue", Fa(n)+" کار عقب‌افتاده دارید", "برای مرور و انتقال آن‌ها به امروز وارد فهرست شوید.",
				"tasks?overdue=1", "overdue:"+today) {
				created++
			}
		}
	}
	if SettingEnabled(s, uid, "notify_habits") {
		hm := now.Format("15:04")
		for _, h := range HabitsToday(s, uid) {
			rt := h.S("remind_time")
			if rt != "" && hm >= rt && !h["done_today"].(bool) {
				if noteAdd(s, uid, "habit", "عادت امروز: "+h.S("name"), "هنوز ثبت نشده است.", "habits", fmt.Sprintf("habit:%d:%s", h.I("id"), today)) {
					created++
				}
			}
		}
	}
	if created > 0 || rand.Intn(40) == 0 {
		s.Exec("DELETE FROM notifications WHERE user_id = ? AND read_at IS NOT NULL AND created_at < ?",
			uid, now.AddDate(0, 0, -60).Format("2006-01-02 15:04:05"))
	}
	return created
}

func NotesRecent(s *Store, uid, limit int) []Row {
	return s.Q("SELECT * FROM notifications WHERE user_id = ? ORDER BY id DESC LIMIT ?", uid, limit)
}

func NotesUnread(s *Store, uid, limit int) []Row {
	return s.Q("SELECT * FROM notifications WHERE user_id = ? AND read_at IS NULL ORDER BY id DESC LIMIT ?", uid, limit)
}

func NotesUnreadCount(s *Store, uid int) int {
	return s.ValInt("SELECT COUNT(*) FROM notifications WHERE user_id = ? AND read_at IS NULL", uid)
}

// NoteOpen marks the note read and returns its link; found=false when it does not exist.
func NoteOpen(s *Store, uid, nid int) (link string, found bool) {
	n := s.One("SELECT * FROM notifications WHERE id = ? AND user_id = ?", nid, uid)
	if n == nil {
		return "", false
	}
	s.Exec("UPDATE notifications SET read_at = ? WHERE id = ? AND user_id = ? AND read_at IS NULL", s.Stamp(), nid, uid)
	return n.S("link"), true
}

func NotesMarkAllRead(s *Store, uid int) {
	s.Exec("UPDATE notifications SET read_at = ? WHERE user_id = ? AND read_at IS NULL", s.Stamp(), uid)
}

func NotesClearRead(s *Store, uid int) {
	s.Exec("DELETE FROM notifications WHERE user_id = ? AND read_at IS NOT NULL", uid)
}

// ============================================================================= calendar / dashboard / overview

func longDate(iso string) string {
	y, m, d := FromISO(iso)
	return fmt.Sprintf("%s %s %s %s", Weekdays[Weekday(iso)], Fa(d), Months[m-1], Fa(y))
}

// CalendarBuild keys: view date first last prev next title today (string) isCurrent (bool)
// days []map{iso,jdate,j,g,weekday,monthName,tasks []Row,today bool,inMonth bool}
// weeks [][]map[string]any (month view only, 7 cells per week, nil for padding; nil in other views)
// conflicts [][2]Row, conflictIds map[int]bool, overdue []Row.
func CalendarBuild(s *Store, uid int, view, date string) map[string]any {
	if view != "day" && view != "week" && view != "month" {
		view = "month"
	}
	today := s.Today()
	if !(viewValidISO(date) && date >= "1930-01-01" && date <= "2200-12-31") {
		date = today
	}
	var first, last, prev, nxt, title string
	switch view {
	case "day":
		first, last = date, date
		prev, nxt, title = AddDays(date, -1), AddDays(date, 1), longDate(date)
	case "week":
		first = AddDays(date, -Weekday(date))
		last = AddDays(first, 6)
		y1, m1, d1 := FromISO(first)
		y2, m2, d2 := FromISO(last)
		title = fmt.Sprintf("%s %s", Fa(d1), Months[m1-1])
		if y1 != y2 {
			title += " " + Fa(y1)
		}
		title += fmt.Sprintf(" تا %s %s %s", Fa(d2), Months[m2-1], Fa(y2))
		prev, nxt = AddDays(first, -7), AddDays(first, 7)
	default:
		jy, jm, _ := FromISO(date)
		first, last = ToISO(jy, jm, 1), ToISO(jy, jm, MonthLength(jy, jm))
		py, pm := jy, jm-1
		if jm == 1 {
			py, pm = jy-1, 12
		}
		ny, nm := jy, jm+1
		if jm == 12 {
			ny, nm = jy+1, 1
		}
		prev, nxt, title = ToISO(py, pm, 1), ToISO(ny, nm, 1), fmt.Sprintf("%s %s", Months[jm-1], Fa(jy))
	}
	allt := TasksBetween(s, uid, first, last)
	byDay := map[string][]Row{}
	for _, t := range allt {
		byDay[t.S("due_date")] = append(byDay[t.S("due_date")], t)
	}
	pairs := Conflicts(allt)
	n := DiffDays(first, last) + 1
	days := make([]map[string]any, 0, n)
	for i := 0; i < n; i++ {
		iso := AddDays(first, i)
		_, jm, jd := FromISO(iso)
		g := 0
		fmt.Sscanf(iso[8:10], "%d", &g)
		tasks := byDay[iso]
		if tasks == nil {
			tasks = []Row{}
		}
		days = append(days, map[string]any{"iso": iso, "jdate": Jdate(iso), "j": jd, "g": g, "weekday": Weekdays[Weekday(iso)],
			"monthName": Months[jm-1], "tasks": tasks, "today": iso == today, "inMonth": true})
	}
	var weeks [][]map[string]any
	if view == "month" {
		cells := make([]map[string]any, Weekday(first))
		cells = append(cells, days...)
		for len(cells)%7 != 0 {
			cells = append(cells, nil)
		}
		for i := 0; i < len(cells); i += 7 {
			weeks = append(weeks, cells[i:i+7])
		}
	}
	return map[string]any{"view": view, "date": date, "first": first, "last": last, "prev": prev, "next": nxt, "title": title, "days": days,
		"weeks": weeks, "today": today, "isCurrent": first <= today && today <= last, "conflicts": pairs,
		"conflictIds": ConflictIDs(pairs), "overdue": TasksOverdue(s, uid, today, 10)}
}

// DashboardBuild keys: greeting name today jy jm jd monthName weekday total done remaining pct overdueCount
// overdue []Row plan []Row planMinutes conflictIds map[int]bool important []Row upcoming []Row habits []Row
// chart []map{label,value} categories []Row; extra typed chart data for chartBars:
// chartLabels []string, chartSeries []Series (one series "تکمیل‌شده", color var(--blue)).
func DashboardBuild(s *Store, uid int, user Row) map[string]any {
	EnsureDefaultCategories(s, uid)
	today := s.Today()
	totals := DayTotals(s, uid, today)
	plan := TasksBetween(s, uid, today, today)
	sort.SliceStable(plan, func(i, j int) bool {
		a, b := plan[i], plan[j]
		ca, cb := a.S("status") == "completed", b.S("status") == "completed"
		if ca != cb {
			return !ca
		}
		ta, tb := a.S("start_time"), b.S("start_time")
		if ta == "" {
			ta = "99:99"
		}
		if tb == "" {
			tb = "99:99"
		}
		if ta != tb {
			return ta < tb
		}
		return a.I("priority") < b.I("priority")
	})
	frm := AddDays(today, -6)
	done := CompletedPerDay(s, uid, frm, today)
	chart := []map[string]any{}
	labels := []string{}
	vals := []float64{}
	for i := 0; i < 7; i++ {
		d := AddDays(frm, i)
		_, jm, jd := FromISO(d)
		l := Fa(jd) + "/" + Fa(jm)
		chart = append(chart, map[string]any{"label": l, "value": done[d]})
		labels = append(labels, l)
		vals = append(vals, float64(done[d]))
	}
	hour := s.Now().Hour()
	jy, jm, jd := FromISO(today)
	planMinutes := 0
	for _, t := range plan {
		if IsOpen(t.S("status")) {
			planMinutes += t.I("duration_min")
		}
	}
	greeting := "شب بخیر"
	switch {
	case hour < 5:
	case hour < 12:
		greeting = "صبح بخیر"
	case hour < 17:
		greeting = "روز بخیر"
	case hour < 21:
		greeting = "عصر بخیر"
	}
	name := user.S("full_name")
	if name == "" {
		name = user.S("username")
	}
	total, dn := totals["total"], totals["done"]
	return map[string]any{"greeting": greeting, "name": name, "today": today, "jy": jy, "jm": jm, "jd": jd,
		"monthName": Months[jm-1], "weekday": Weekdays[Weekday(today)], "total": total, "done": dn, "remaining": total - dn,
		"pct": pct(dn, total), "overdueCount": CountOpenBefore(s, uid, today), "overdue": TasksOverdue(s, uid, today, 5), "plan": plan,
		"planMinutes": planMinutes, "conflictIds": ConflictIDs(Conflicts(plan)),
		"important": TasksOpenByPriority(s, uid, 2, 6), "upcoming": TasksUpcoming(s, uid, today, 5),
		"habits": HabitsToday(s, uid), "chart": chart, "categories": CategoriesList(s, uid),
		"chartLabels": labels, "chartSeries": []Series{{Name: "تکمیل‌شده", Color: "var(--blue)", Values: vals}}}
}

// OverviewPanel keys: projectCount total done open pct dueToday overdue status (map[string]int) categories []Row
// previousLogin Row(or nil) activity []Row activityTotal.
func OverviewPanel(s *Store, uid int, allActivity bool) map[string]any {
	totals := TaskTotals(s, uid)
	today := s.Today()
	status := StatusCounts(s, uid)
	return map[string]any{"projectCount": s.ValInt("SELECT COUNT(*) FROM projects WHERE user_id = ?", uid),
		"total": totals["total"], "done": totals["done"], "open": status["todo"] + status["in_progress"],
		"pct": pct(totals["done"], totals["total"]), "dueToday": CountOpenDueUntil(s, uid, today),
		"overdue": CountOpenBefore(s, uid, today), "status": status, "categories": CategoriesList(s, uid),
		"previousLogin": PreviousLogin(s, uid), "activity": RecentActivity(s, uid, allActivity),
		"activityTotal": s.ValInt("SELECT COUNT(*) FROM activity WHERE user_id = ?", uid)}
}

// ============================================================================= analytics

func perDayTotal(m map[string]int, a, b string) int {
	t := 0
	for d, c := range m {
		if a <= d && d <= b {
			t += c
		}
	}
	return t
}

// AnalyticsReport keys: status (map[string]int) open completed cancelled pct overdue minutesTotal minutesWeek minutesMonth
// daily/weekly/monthly []map{label,done,created[,minutes]} breakdown []Row topCategory Row(or nil) habits []Row
// habitAvg (int or nil) cmpWeek/cmpMonth map{done,prevDone,doneDelta,minutes,prevMinutes,minutesDelta} (deltas: int or nil=new).
// Typed chart inputs: dailyLabels []string, dailySeries []Series (تکمیل‌شده var(--blue), ساخته‌شده var(--muted)),
// weeklyLabels []string, weeklySeries []Series (تکمیل‌شده var(--cyan)), monthlyLabels []string, monthlyValues []float64,
// statusSegments []Segment (label,value,color for each status in order).
func AnalyticsReport(s *Store, uid int) map[string]any {
	today := s.Today()
	weekStart := AddDays(today, -Weekday(today))
	jy, jm, _ := FromISO(today)
	type mo struct {
		y, m     int
		from, to string
	}
	var months []mo
	for i := 5; i >= 0; i-- {
		t := jy*12 + jm - 1 - i
		y, m := floorDiv(t, 12), floorMod(t, 12)+1
		months = append(months, mo{y, m, ToISO(y, m, 1), ToISO(y, m, MonthLength(y, m))})
	}
	type wk struct{ from, to string }
	var weeks []wk
	for i := 7; i >= 0; i-- {
		st := AddDays(weekStart, -7*i)
		weeks = append(weeks, wk{st, AddDays(st, 6)})
	}
	earliest := months[0].from
	if weeks[0].from < earliest {
		earliest = weeks[0].from
	}
	if d := AddDays(today, -13); d < earliest {
		earliest = d
	}
	done := CompletedPerDay(s, uid, earliest, today)
	created := CreatedPerDay(s, uid, earliest, today)

	daily := []map[string]any{}
	var dl []string
	var dd, dc []float64
	for i := 13; i >= 0; i-- {
		d := AddDays(today, -i)
		_, m, day := FromISO(d)
		l := Fa(day) + "/" + Fa(m)
		daily = append(daily, map[string]any{"label": l, "done": done[d], "created": created[d]})
		dl = append(dl, l)
		dd = append(dd, float64(done[d]))
		dc = append(dc, float64(created[d]))
	}
	weekly := []map[string]any{}
	var wl []string
	var wv []float64
	for _, w := range weeks {
		_, m, d := FromISO(w.from)
		l := Fa(d) + " " + Months[m-1]
		n := perDayTotal(done, w.from, w.to)
		weekly = append(weekly, map[string]any{"label": l, "done": n, "created": perDayTotal(created, w.from, w.to),
			"minutes": MinutesCompleted(s, uid, w.from, w.to)})
		wl = append(wl, l)
		wv = append(wv, float64(n))
	}
	monthly := []map[string]any{}
	var ml []string
	var mv []float64
	for _, m := range months {
		n := perDayTotal(done, m.from, m.to)
		monthly = append(monthly, map[string]any{"label": Months[m.m-1], "done": n, "created": perDayTotal(created, m.from, m.to),
			"minutes": MinutesCompleted(s, uid, m.from, m.to)})
		ml = append(ml, Months[m.m-1])
		mv = append(mv, float64(n))
	}
	status := StatusCounts(s, uid)
	considered := 0
	for _, n := range status {
		considered += n
	}
	considered -= status["cancelled"]
	breakdown := CategoryBreakdown(s, uid)
	habitList := HabitsOverview(s, uid)

	delta := func(a, b int) any {
		if b == 0 {
			if a == 0 {
				return 0
			}
			return nil
		}
		return pyRound(float64(a-b) * 100 / float64(b))
	}
	compare := func(now, prev map[string]any) map[string]any {
		return map[string]any{"done": now["done"], "prevDone": prev["done"], "doneDelta": delta(toInt(now["done"]), toInt(prev["done"])),
			"minutes": now["minutes"], "prevMinutes": prev["minutes"], "minutesDelta": delta(toInt(now["minutes"]), toInt(prev["minutes"]))}
	}
	var top any
	if len(breakdown) > 0 {
		top = breakdown[0]
	}
	var habitAvg any
	if len(habitList) > 0 {
		sum := 0
		for _, h := range habitList {
			sum += h.I("adherence")
		}
		habitAvg = pyRound(float64(sum) / float64(len(habitList)))
	}
	segs := []Segment{}
	for _, st := range Statuses {
		segs = append(segs, Segment{Label: st.Label, Value: float64(status[st.Key]), Color: st.Color})
	}
	return map[string]any{"status": status, "open": status["todo"] + status["in_progress"], "completed": status["completed"],
		"cancelled": status["cancelled"], "pct": pct(status["completed"], considered),
		"overdue": CountOpenBefore(s, uid, today), "minutesTotal": MinutesCompleted(s, uid, "0000-01-01", "9999-12-31"),
		"minutesWeek": weekly[7]["minutes"], "minutesMonth": monthly[5]["minutes"], "daily": daily, "weekly": weekly,
		"monthly": monthly, "breakdown": breakdown, "topCategory": top, "habits": habitList, "habitAvg": habitAvg,
		"cmpWeek": compare(weekly[7], weekly[6]), "cmpMonth": compare(monthly[5], monthly[4]),
		"dailyLabels": dl, "dailySeries": []Series{{"تکمیل‌شده", "var(--blue)", dd}, {"ساخته‌شده", "var(--muted)", dc}},
		"weeklyLabels": wl, "weeklySeries": []Series{{"تکمیل‌شده", "var(--cyan)", wv}},
		"monthlyLabels": ml, "monthlyValues": mv, "statusSegments": segs}
}
