package planner

// Business logic part 1: projects, categories, tasks and task queries (port of domain.py lines 1-495).

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const openSQL = "('todo','in_progress')"

var isoRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func validISO(s string) bool {
	if !isoRe.MatchString(s) {
		return false
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

// intOf parses v as an integer (Persian digits ok); returns def when it is not a plain integer.
func intOf(v any, def int) int {
	if v == nil {
		return def
	}
	if n, ok := v.(int); ok {
		return n
	}
	if n, ok := v.(int64); ok {
		return int(n)
	}
	t := ToLatinDigits(strings.TrimSpace(toStr(v)))
	n, err := strconv.Atoi(t)
	if err != nil {
		return def
	}
	return n
}

// fstr reads a string from a form-like map (nil -> "").
func fstr(f map[string]any, k string) string { return toStr(f[k]) }

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != "" && x != "0"
	}
	return toInt(v) != 0
}

// ============================================================================= projects

func ProjectFind(s *Store, uid, pid int) Row {
	return s.One("SELECT * FROM projects WHERE id = ? AND user_id = ?", pid, uid)
}

func ProjectGet(s *Store, uid, pid int) (Row, error) {
	p := ProjectFind(s, uid, pid)
	if p == nil {
		return nil, &NotFound{"این پروژه پیدا نشد."}
	}
	return p, nil
}

func ProjectsAll(s *Store, uid int) []Row {
	return s.Q("SELECT * FROM projects WHERE user_id = ? ORDER BY id", uid)
}

func ProjectsWithProgress(s *Store, uid int) []Row {
	return s.Q(`SELECT p.*, COUNT(t.id) AS total, COALESCE(SUM(t.status = 'completed'), 0) AS done
                        FROM projects p LEFT JOIN tasks t ON t.project_id = p.id AND t.user_id = p.user_id
                       WHERE p.user_id = ? GROUP BY p.id ORDER BY p.id`, uid)
}

func ProjectCreate(s *Store, uid int, name string) (int, error) {
	name = strings.TrimSpace(clip(strings.TrimSpace(name), 60))
	if name == "" {
		return 0, NewValidation("name", "نام پروژه را وارد کنید.")
	}
	n := s.ValInt("SELECT COUNT(*) FROM projects WHERE user_id = ?", uid)
	pid := s.Insert("INSERT INTO projects (user_id, name, color) VALUES (?,?,?)", uid, name, Colors[n%len(Colors)])
	LogActivity(s, uid, "project_add", name)
	return pid, nil
}

func ProjectDelete(s *Store, uid, pid int) error {
	p, err := ProjectGet(s, uid, pid)
	if err != nil {
		return err
	}
	s.Exec("DELETE FROM projects WHERE id = ? AND user_id = ?", pid, uid)
	LogActivity(s, uid, "project_delete", p.S("name"))
	return nil
}

// ============================================================================= categories

func CategoriesList(s *Store, uid int) []Row {
	EnsureDefaultCategories(s, uid)
	return s.Q(`SELECT c.*,
        (SELECT COUNT(*) FROM tasks t WHERE t.category_id = c.id AND t.user_id = c.user_id) AS task_count,
        (SELECT COUNT(*) FROM tasks t WHERE t.category_id = c.id AND t.user_id = c.user_id AND t.status = 'completed') AS done_count
        FROM categories c WHERE c.user_id = ? ORDER BY c.sort_order, c.id`, uid)
}

func CategoryFind(s *Store, uid, cid int) Row {
	return s.One("SELECT * FROM categories WHERE id = ? AND user_id = ?", cid, uid)
}

func CategoryGet(s *Store, uid, cid int) (Row, error) {
	c := CategoryFind(s, uid, cid)
	if c == nil {
		return nil, &NotFound{"این دسته‌بندی پیدا نشد."}
	}
	return c, nil
}

func categoryClean(f map[string]any) (name, icon, color, desc string, err error) {
	name = strings.TrimSpace(clip(strings.TrimSpace(fstr(f, "name")), 40))
	if name == "" {
		return "", "", "", "", NewValidation("name", "نام دسته‌بندی را وارد کنید.")
	}
	icon = "📌"
	for _, i := range Icons {
		if i == fstr(f, "icon") {
			icon = i
		}
	}
	color = Colors[0]
	if ValidColor(fstr(f, "color")) {
		color = strings.ToLower(fstr(f, "color"))
	}
	desc = clip(strings.TrimSpace(fstr(f, "description")), 200)
	return
}

var errCategoryDup = &ConflictError{"دسته‌بندی دیگری با این نام دارید."}

func CategoryCreate(s *Store, uid int, f map[string]any) (int, error) {
	name, icon, color, desc, err := categoryClean(f)
	if err != nil {
		return 0, err
	}
	EnsureDefaultCategories(s, uid)
	order := s.ValInt("SELECT COALESCE(MAX(sort_order),0)+1 FROM categories WHERE user_id = ?", uid)
	cid, e := s.TryInsert("INSERT INTO categories (user_id, name, icon, color, description, sort_order, created_at) VALUES (?,?,?,?,?,?,?)",
		uid, name, icon, color, desc, order, s.Stamp())
	if e != nil {
		if IsConstraint(e) {
			return 0, errCategoryDup
		}
		panic(dbError{e})
	}
	LogActivity(s, uid, "category_add", name)
	return cid, nil
}

func CategoryUpdate(s *Store, uid, cid int, f map[string]any) error {
	if _, err := CategoryGet(s, uid, cid); err != nil {
		return err
	}
	name, icon, color, desc, err := categoryClean(f)
	if err != nil {
		return err
	}
	if _, e := s.TryExec("UPDATE categories SET name=?, icon=?, color=?, description=? WHERE id=? AND user_id=?", name, icon, color, desc, cid, uid); e != nil {
		if IsConstraint(e) {
			return errCategoryDup
		}
		panic(dbError{e})
	}
	LogActivity(s, uid, "category_edit", name)
	return nil
}

func CategoryDelete(s *Store, uid, cid int) error {
	c, err := CategoryGet(s, uid, cid)
	if err != nil {
		return err
	}
	s.Exec("DELETE FROM categories WHERE id = ? AND user_id = ?", cid, uid)
	LogActivity(s, uid, "category_delete", c.S("name"))
	return nil
}

// CategoryMove moves a category up (direction < 0) or down.
func CategoryMove(s *Store, uid, cid, direction int) error {
	if _, err := CategoryGet(s, uid, cid); err != nil {
		return err
	}
	var ids []int
	for _, r := range s.Q("SELECT id FROM categories WHERE user_id = ? ORDER BY sort_order, id", uid) {
		ids = append(ids, r.I("id"))
	}
	i := -1
	for k, id := range ids {
		if id == cid {
			i = k
		}
	}
	if i < 0 {
		return nil
	}
	j := i + 1
	if direction < 0 {
		j = i - 1
	}
	if j < 0 || j >= len(ids) {
		return nil
	}
	ids[i], ids[j] = ids[j], ids[i]
	for pos, c := range ids {
		s.Exec("UPDATE categories SET sort_order = ? WHERE id = ? AND user_id = ?", pos+1, c, uid)
	}
	return nil
}

// ============================================================================= tasks

const TaskSelect = `SELECT t.*, p.name AS project_name, p.color AS project_color,
                        c.name AS category_name, c.icon AS category_icon, c.color AS category_color
                   FROM tasks t
                   LEFT JOIN projects p ON p.id = t.project_id AND p.user_id = t.user_id
                   LEFT JOIN categories c ON c.id = t.category_id AND c.user_id = t.user_id`

var TaskWritable = []string{"project_id", "category_id", "title", "description", "priority", "status", "start_date", "due_date",
	"start_time", "duration_min", "progress", "remind_before", "repeat_type", "repeat_every", "repeat_days",
	"repeat_until", "series_id", "completed_at"}

const closedSQL = "CASE WHEN t.status IN ('completed','cancelled') THEN 1 ELSE 0 END"
const DefaultOrder = closedSQL + ", t.priority, t.due_date IS NULL, t.due_date, t.start_time IS NULL, t.start_time, t.id"

// Sorts maps the ?sort= keys of /tasks to ORDER BY clauses ("smart" is the default).
var Sorts = map[string]string{
	"smart":    DefaultOrder,
	"due":      closedSQL + ", t.due_date IS NULL, t.due_date, t.start_time IS NULL, t.start_time, t.priority, t.id",
	"due_desc": "t.due_date IS NULL, t.due_date DESC, t.id DESC",
	"priority": closedSQL + ", t.priority, t.due_date IS NULL, t.due_date, t.id",
	"created":  "t.id DESC",
}

const PerPage = 50

func TaskFind(s *Store, uid, tid int) Row {
	return s.One(TaskSelect+" WHERE t.id = ? AND t.user_id = ?", tid, uid)
}

func TaskGet(s *Store, uid, tid int) (Row, error) {
	t := TaskFind(s, uid, tid)
	if t == nil {
		return nil, &NotFound{"این کار پیدا نشد."}
	}
	return t, nil
}

// TaskInsert inserts a task (only TaskWritable keys); returns the id. Constraint violations come back as errors.
func TaskInsert(s *Store, uid int, data map[string]any) (int, error) {
	cols := []string{}
	args := []any{uid, s.Stamp(), s.Stamp()}
	for _, c := range TaskWritable {
		if v, ok := data[c]; ok {
			cols = append(cols, c)
			args = append(args, v)
		}
	}
	q := "INSERT INTO tasks (user_id, created_at, updated_at" + strings.Join(append([]string{""}, cols...), ", ") +
		") VALUES (?,?,?" + strings.Repeat(",?", len(cols)) + ")"
	return s.TryInsert(q, args...)
}

// TaskUpdateRow updates the given columns; returns whether a row changed.
func TaskUpdateRow(s *Store, uid, tid int, data map[string]any) (bool, error) {
	var sets []string
	var args []any
	for _, c := range TaskWritable {
		if v, ok := data[c]; ok {
			sets = append(sets, c+" = ?")
			args = append(args, v)
		}
	}
	if len(sets) == 0 {
		return false, nil
	}
	args = append(args, s.Stamp(), tid, uid)
	n, err := s.TryExec("UPDATE tasks SET "+strings.Join(sets, ", ")+", updated_at = ? WHERE id = ? AND user_id = ?", args...)
	return n > 0, err
}

func mustUpdate(s *Store, uid, tid int, data map[string]any) error {
	_, err := TaskUpdateRow(s, uid, tid, data)
	return dbOrConstraint(err)
}

var errDupOccurrence = NewValidation("due", "در این روز از همین کار تکرارشونده قبلاً یک نمونه وجود دارد.")

func dbOrConstraint(err error) error {
	if err == nil {
		return nil
	}
	if IsConstraint(err) {
		return errDupOccurrence
	}
	panic(dbError{err})
}

func addErr(errs map[string][]string, k, m string) { errs[k] = append(errs[k], m) }

func normalize(s *Store, uid int, f map[string]any, old Row) (map[string]any, error) {
	errs := map[string][]string{}
	title := strings.TrimSpace(clip(strings.TrimSpace(fstr(f, "title")), 200))
	if title == "" {
		errs["title"] = []string{"عنوان کار را وارد کنید."}
	}
	description := clip(strings.TrimSpace(fstr(f, "description")), 2000)

	jd := func(key, label string) string {
		v, err := ParseJalali(fstr(f, key))
		if err != nil {
			addErr(errs, key, label+" معتبر نیست. نمونه درست: ۱۴۰۵/۰۸/۱۵")
			return ""
		}
		return v
	}
	start := jd("start", "تاریخ شروع")
	due := jd("due", "تاریخ سررسید")
	if start != "" && due != "" && start > due {
		addErr(errs, "due", "تاریخ سررسید نباید قبل از تاریخ شروع باشد.")
	}
	startTime, err := ParseTime(fstr(f, "start_time"))
	if err != nil {
		startTime = ""
		errs["start_time"] = []string{"ساعت معتبر نیست. نمونه: ۱۴:۳۰"}
	}
	raw := ToLatinDigits(strings.TrimSpace(fstr(f, "duration")))
	var duration any
	if raw != "" {
		n, e := strconv.Atoi(raw)
		if e != nil || strings.ContainsAny(raw, "+-") || n < 1 || n > 1440 {
			errs["duration"] = []string{"مدت زمان باید بین ۱ تا ۱۴۴۰ دقیقه باشد."}
		} else {
			duration = n
		}
	}
	priority := intOf(f["priority"], 3)
	if !ValidPriority(priority) {
		priority = 3
	}
	status := fstr(f, "status")
	if status == "" {
		status = "todo"
		if old != nil {
			status = old.S("status")
		}
	}
	if !ValidStatus(status) {
		status = "todo"
	}
	progDefault := 0
	if old != nil {
		progDefault = old.I("progress")
	}
	prog := progDefault
	if v, ok := f["progress"]; ok {
		prog = intOf(v, 0)
	}
	progress := max(0, min(100, prog))
	switch {
	case status == "completed":
		progress = 100
	case progress == 100 && status != "cancelled":
		status = "completed"
	case progress > 0 && status == "todo":
		status = "in_progress"
	}
	var remind any
	if r := f["remind_before"]; r != nil && toStr(r) != "" {
		n := intOf(r, -1)
		if _, ok := ReminderLabel(n); ok {
			remind = n
		}
	}
	if remind != nil && due == "" && start == "" {
		errs["remind_before"] = []string{"برای یادآوری، تاریخ سررسید یا شروع را مشخص کنید."}
	}
	rtype := fstr(f, "repeat_type")
	if rtype == "" || !ValidRepeat(rtype) {
		rtype = "none"
	}
	every := max(1, min(365, intOf(f["repeat_every"], 1)))
	var days []int
	switch d := f["repeat_days"].(type) {
	case nil:
	case []string:
		days = ParseDays(d)
	default:
		days = ParseDays(d)
	}
	until := jd("repeat_until", "تاریخ پایان تکرار")
	if rtype == "weekdays" && len(days) == 0 {
		errs["repeat_days"] = []string{"حداقل یک روز هفته را برای تکرار انتخاب کنید."}
	}
	if rtype != "none" {
		if due == "" {
			due = start
		}
		if due == "" {
			due = s.Today()
		}
		if until != "" && until < due {
			errs["repeat_until"] = []string{"پایان تکرار نباید قبل از سررسید باشد."}
		}
	}
	var cid any
	if c := intOf(f["category_id"], 0); c > 0 && CategoryFind(s, uid, c) != nil {
		cid = c
	}
	var pid any
	if p := intOf(f["project_id"], 0); p > 0 && ProjectFind(s, uid, p) != nil {
		pid = p
	}
	if len(errs) > 0 {
		return nil, &ValidationError{errs}
	}
	nz := func(v string) any {
		if v == "" {
			return nil
		}
		return v
	}
	rdays := ""
	if rtype == "weekdays" {
		parts := make([]string, len(days))
		for i, d := range days {
			parts[i] = strconv.Itoa(d)
		}
		rdays = strings.Join(parts, ",")
	}
	var runtil any
	if rtype != "none" {
		runtil = nz(until)
	}
	var completed any
	if status == "completed" {
		completed = s.Stamp()
	}
	return map[string]any{"title": title, "description": description, "category_id": cid, "project_id": pid, "priority": priority,
		"status": status, "start_date": nz(start), "due_date": nz(due), "start_time": nz(startTime), "duration_min": duration,
		"progress": progress, "remind_before": remind, "repeat_type": rtype, "repeat_every": every,
		"repeat_days": rdays, "repeat_until": runtil, "completed_at": completed}, nil
}

func TaskCreate(s *Store, uid int, f map[string]any) (int, error) {
	data, err := normalize(s, uid, f, nil)
	if err != nil {
		return 0, err
	}
	tid, e := TaskInsert(s, uid, data)
	if e != nil {
		return 0, dbOrConstraint(e)
	}
	if data["repeat_type"] != "none" {
		if err := mustUpdate(s, uid, tid, map[string]any{"series_id": tid}); err != nil {
			return 0, err
		}
	}
	LogActivity(s, uid, "task_add", toStr(data["title"]))
	return tid, nil
}

func TaskEdit(s *Store, uid, tid int, f map[string]any) error {
	old, err := TaskGet(s, uid, tid)
	if err != nil {
		return err
	}
	data, err := normalize(s, uid, f, old)
	if err != nil {
		return err
	}
	if data["repeat_type"] == "none" {
		data["series_id"] = nil
	} else if sid := old.I("series_id"); sid != 0 {
		data["series_id"] = sid
	} else {
		data["series_id"] = tid
	}
	if data["status"] == "completed" {
		if c := old.S("completed_at"); c != "" {
			data["completed_at"] = c
		} else {
			data["completed_at"] = s.Stamp()
		}
	} else {
		data["completed_at"] = nil
	}
	if err := mustUpdate(s, uid, tid, data); err != nil {
		return err
	}
	if data["status"] != old.S("status") {
		afterStatusChange(s, uid, mustTask(s, uid, tid), old.S("status"))
	}
	LogActivity(s, uid, "task_edit", toStr(data["title"]))
	return nil
}

func mustTask(s *Store, uid, tid int) Row {
	t, err := TaskGet(s, uid, tid)
	Must(err)
	return t
}

func TaskSetStatus(s *Store, uid, tid int, status string) error {
	task, err := TaskGet(s, uid, tid)
	if err != nil {
		return err
	}
	if !ValidStatus(status) {
		return NewValidation("status", "وضعیت نامعتبر است.")
	}
	if status == task.S("status") {
		return nil
	}
	var progress int
	switch {
	case status == "completed":
		progress = 100
	case status == "todo":
		progress = 0
	default:
		progress = task.I("progress")
		if progress == 100 {
			progress = 0
		}
	}
	if status == "cancelled" {
		progress = task.I("progress")
	}
	var completed any
	if status == "completed" {
		completed = s.Stamp()
	}
	if err := mustUpdate(s, uid, tid, map[string]any{"status": status, "progress": progress, "completed_at": completed}); err != nil {
		return err
	}
	afterStatusChange(s, uid, mustTask(s, uid, tid), task.S("status"))
	action := "task_status"
	if status == "completed" {
		action = "task_done"
	} else if status == "todo" && task.S("status") == "completed" {
		action = "task_undone"
	}
	LogActivity(s, uid, action, task.S("title"))
	return nil
}

func TaskToggle(s *Store, uid, tid int) error {
	task, err := TaskGet(s, uid, tid)
	if err != nil {
		return err
	}
	next := "completed"
	if task.S("status") == "completed" {
		next = "todo"
	}
	return TaskSetStatus(s, uid, tid, next)
}

func TaskScheduleToday(s *Store, uid, tid int) error {
	return TaskMove(s, uid, tid, s.Today(), "task_today")
}

// TaskMove sets a new due date (ISO), shifting the start date by the same amount. action defaults to "task_move".
func TaskMove(s *Store, uid, tid int, iso string, action ...string) error {
	act := "task_move"
	if len(action) > 0 {
		act = action[0]
	}
	task, err := TaskGet(s, uid, tid)
	if err != nil {
		return err
	}
	if !validISO(iso) {
		return NewValidation("date", "تاریخ معتبر نیست.")
	}
	data := map[string]any{"due_date": iso}
	sd, dd := task.S("start_date"), task.S("due_date")
	if sd != "" && dd != "" {
		data["start_date"] = AddDays(iso, -DiffDays(sd, dd))
	} else if sd != "" && sd > iso {
		data["start_date"] = iso
	}
	if err := mustUpdate(s, uid, tid, data); err != nil {
		return err
	}
	LogActivity(s, uid, act, task.S("title"))
	return nil
}

func TaskSetStartTime(s *Store, uid, tid int, timeText string) error {
	task, err := TaskGet(s, uid, tid)
	if err != nil {
		return err
	}
	t, e := ParseTime(timeText)
	if e != nil {
		return NewValidation("start_time", "ساعت معتبر نیست.")
	}
	var v any
	if t != "" {
		v = t
	}
	if err := mustUpdate(s, uid, tid, map[string]any{"start_time": v}); err != nil {
		return err
	}
	LogActivity(s, uid, "task_move", task.S("title"))
	return nil
}

func TaskDelete(s *Store, uid, tid int) error {
	task, err := TaskGet(s, uid, tid)
	if err != nil {
		return err
	}
	s.Exec("DELETE FROM tasks WHERE id = ? AND user_id = ?", tid, uid)
	LogActivity(s, uid, "task_delete", task.S("title"))
	return nil
}

func afterStatusChange(s *Store, uid int, task Row, previous string) {
	closed := func(x string) bool { return x == "completed" || x == "cancelled" }
	if closed(task.S("status")) && !closed(previous) {
		SpawnNext(s, uid, task)
	}
}

// SpawnNext: a recurring task that was just closed creates exactly one next occurrence. Returns its id or 0.
func SpawnNext(s *Store, uid int, task Row) int {
	rt := task.S("repeat_type")
	if rt == "" || rt == "none" {
		return 0
	}
	base := task.S("due_date")
	if base == "" {
		base = task.S("start_date")
	}
	if base == "" {
		return 0
	}
	days := ParseDays(task.S("repeat_days"))
	every := task.I("repeat_every")
	nxt := NextOccurrence(base, rt, every, days)
	today := s.Today()
	for guard := 0; nxt != "" && nxt < today && guard < 400; guard++ {
		nxt = NextOccurrence(nxt, rt, every, days)
	}
	if nxt == "" || (task.S("repeat_until") != "" && nxt > task.S("repeat_until")) {
		return 0
	}
	series := task.I("series_id")
	if series == 0 {
		series = task.I("id")
	}
	if s.Val("SELECT 1 FROM tasks WHERE user_id = ? AND series_id = ? AND due_date = ?", uid, series, nxt) != nil {
		return 0
	}
	var start any
	if task.S("start_date") != "" && task.S("due_date") != "" {
		start = AddDays(nxt, -DiffDays(task.S("start_date"), task.S("due_date")))
	}
	id, err := TaskInsert(s, uid, map[string]any{
		"title": task["title"], "description": task["description"], "category_id": task["category_id"],
		"project_id": task["project_id"], "priority": task["priority"], "status": "todo", "progress": 0,
		"start_date": start, "due_date": nxt, "start_time": task["start_time"], "duration_min": task["duration_min"],
		"remind_before": task["remind_before"], "repeat_type": task["repeat_type"], "repeat_every": task["repeat_every"],
		"repeat_days": task["repeat_days"], "repeat_until": task["repeat_until"], "series_id": series})
	if err != nil {
		if IsConstraint(err) {
			return 0
		}
		panic(dbError{err})
	}
	return id
}

// TaskListing returns {"data": []Row, "total": int, "page": int, "pages": int}.
// f keys: q, category_id, priority, project_id, status ("open"/status key), overdue.
func TaskListing(s *Store, uid int, f map[string]any, sort string, page int) map[string]any {
	today := s.Today()
	page = max(1, page)
	where := "t.user_id = ?"
	params := []any{uid}
	if q := fstr(f, "q"); q != "" {
		r := strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_")
		like := "%" + r.Replace(q) + "%"
		where += " AND (t.title LIKE ? ESCAPE '\\' OR t.description LIKE ? ESCAPE '\\')"
		params = append(params, like, like)
	}
	if n := toInt(f["category_id"]); n != 0 {
		where += " AND t.category_id = ?"
		params = append(params, n)
	}
	if n := toInt(f["priority"]); n != 0 {
		where += " AND t.priority = ?"
		params = append(params, n)
	}
	if n := toInt(f["project_id"]); n != 0 {
		where += " AND t.project_id = ?"
		params = append(params, n)
	}
	st := fstr(f, "status")
	if st == "open" {
		where += " AND t.status IN ('todo','in_progress')"
	} else if ValidStatus(st) {
		where += " AND t.status = ?"
		params = append(params, st)
	}
	if truthy(f["overdue"]) {
		where += " AND t.status IN ('todo','in_progress') AND t.due_date < ?"
		params = append(params, today)
	}
	order, ok := Sorts[sort]
	if !ok {
		order = DefaultOrder
	}
	total := s.ValInt("SELECT COUNT(*) FROM tasks t WHERE "+where, params...)
	pages := max(1, (total+PerPage-1)/PerPage)
	page = min(page, pages)
	data := s.Q(fmt.Sprintf("%s WHERE %s ORDER BY %s LIMIT ? OFFSET ?", TaskSelect, where, order),
		append(append([]any{}, params...), PerPage, (page-1)*PerPage)...)
	return map[string]any{"data": data, "total": total, "page": page, "pages": pages}
}

func TasksForProject(s *Store, uid, pid int) []Row {
	return s.Q(TaskSelect+" WHERE t.user_id = ? AND t.project_id = ? ORDER BY "+DefaultOrder, uid, pid)
}

func TasksBetween(s *Store, uid int, a, b string) []Row {
	return s.Q(TaskSelect+" WHERE t.user_id = ? AND t.due_date BETWEEN ? AND ? AND t.status <> 'cancelled' "+
		"ORDER BY t.start_time IS NULL, t.start_time, t.priority, t.id", uid, a, b)
}

func TasksOverdue(s *Store, uid int, today string, limit int) []Row {
	return s.Q(TaskSelect+" WHERE t.user_id = ? AND t.status IN "+openSQL+" AND t.due_date < ? "+
		"ORDER BY t.due_date, t.priority, t.id LIMIT ?", uid, today, limit)
}

func TasksOpenByPriority(s *Store, uid, maxP, limit int) []Row {
	return s.Q(TaskSelect+" WHERE t.user_id = ? AND t.status IN "+openSQL+" AND t.priority <= ? "+
		"ORDER BY t.priority, t.due_date IS NULL, t.due_date, t.id LIMIT ?", uid, maxP, limit)
}

func TasksUpcoming(s *Store, uid int, after string, limit int) []Row {
	return s.Q(TaskSelect+" WHERE t.user_id = ? AND t.status IN "+openSQL+" AND t.due_date > ? "+
		"ORDER BY t.due_date, t.start_time IS NULL, t.start_time, t.priority LIMIT ?", uid, after, limit)
}

func TasksOpenOnDay(s *Store, uid int, d string) []Row {
	return s.Q(TaskSelect+" WHERE t.user_id = ? AND t.due_date = ? AND t.status IN "+openSQL+" "+
		"ORDER BY t.start_time IS NULL, t.start_time, t.priority, t.id", uid, d)
}

// StatusCounts has every status key (0 when none).
func StatusCounts(s *Store, uid int) map[string]int {
	out := map[string]int{}
	for _, st := range Statuses {
		out[st.Key] = 0
	}
	for _, r := range s.Q("SELECT status, COUNT(*) AS n FROM tasks WHERE user_id = ? GROUP BY status", uid) {
		out[r.S("status")] = r.I("n")
	}
	return out
}

func CountOpenBefore(s *Store, uid int, d string) int {
	return s.ValInt("SELECT COUNT(*) FROM tasks WHERE user_id = ? AND status IN "+openSQL+" AND due_date < ?", uid, d)
}

func CountOpenDueUntil(s *Store, uid int, d string) int {
	return s.ValInt("SELECT COUNT(*) FROM tasks WHERE user_id = ? AND status IN "+openSQL+" AND due_date <= ?", uid, d)
}

// TaskTotals returns {"total": int, "done": int} (cancelled excluded).
func TaskTotals(s *Store, uid int) map[string]int {
	r := s.One("SELECT COUNT(*) AS total, COALESCE(SUM(status='completed'),0) AS done FROM tasks WHERE user_id = ? AND status <> 'cancelled'", uid)
	return map[string]int{"total": r.I("total"), "done": r.I("done")}
}

func DayTotals(s *Store, uid int, d string) map[string]int {
	r := s.One("SELECT COUNT(*) AS total, COALESCE(SUM(status='completed'),0) AS done FROM tasks "+
		"WHERE user_id = ? AND due_date = ? AND status <> 'cancelled'", uid, d)
	return map[string]int{"total": r.I("total"), "done": r.I("done")}
}

func CompletedPerDay(s *Store, uid int, a, b string) map[string]int {
	out := map[string]int{}
	for _, r := range s.Q("SELECT COALESCE(substr(completed_at,1,10), due_date) AS d, COUNT(*) AS n FROM tasks WHERE user_id = ? AND status = 'completed' "+
		"AND COALESCE(substr(completed_at,1,10), due_date) BETWEEN ? AND ? GROUP BY d", uid, a, b) {
		out[r.S("d")] = r.I("n")
	}
	return out
}

func CreatedPerDay(s *Store, uid int, a, b string) map[string]int {
	out := map[string]int{}
	for _, r := range s.Q("SELECT substr(created_at,1,10) AS d, COUNT(*) AS n FROM tasks WHERE user_id = ? AND substr(created_at,1,10) BETWEEN ? AND ? GROUP BY d", uid, a, b) {
		out[r.S("d")] = r.I("n")
	}
	return out
}

func MinutesCompleted(s *Store, uid int, a, b string) int {
	return s.ValInt("SELECT COALESCE(SUM(duration_min),0) FROM tasks WHERE user_id = ? AND status = 'completed' "+
		"AND COALESCE(substr(completed_at,1,10), due_date) BETWEEN ? AND ?", uid, a, b)
}

func CategoryBreakdown(s *Store, uid int) []Row {
	return s.Q(`SELECT c.id, COALESCE(c.name,'بدون دسته') AS name, COALESCE(c.color,'#64748b') AS color, COALESCE(c.icon,'•') AS icon,
        COUNT(*) AS total, SUM(t.status='completed') AS done,
        COALESCE(SUM(CASE WHEN t.status='completed' THEN t.duration_min END),0) AS minutes
        FROM tasks t LEFT JOIN categories c ON c.id = t.category_id AND c.user_id = t.user_id
        WHERE t.user_id = ? AND t.status <> 'cancelled' GROUP BY c.id ORDER BY total DESC`, uid)
}
