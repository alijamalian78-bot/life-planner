package planner

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

func (c *Ctx) formTask() map[string]any {
	g := func(k string, n int) string { return clip(c.FormGet(k), n) }
	or := func(v, d string) string {
		if v == "" {
			return d
		}
		return v
	}
	days := c.FormList("repeat_days")
	if days == nil {
		days = []string{}
	}
	return map[string]any{"title": g("title", 200), "description": g("description", 2000), "category_id": c.FormGet("category_id"),
		"project_id": c.FormGet("project_id"), "priority": c.FormGet("priority"), "status": or(c.FormGet("status"), "todo"),
		"start": c.FormGet("start"), "due": c.FormGet("due"), "start_time": c.FormGet("start_time"), "duration": c.FormGet("duration"),
		"progress": or(c.FormGet("progress"), "0"), "remind_before": c.FormGet("remind_before"),
		"repeat_type": or(c.FormGet("repeat_type"), "none"), "repeat_every": or(c.FormGet("repeat_every"), "1"),
		"repeat_days": days, "repeat_until": c.FormGet("repeat_until")}
}

func strSet(v any) map[string]bool {
	out := map[string]bool{}
	switch x := v.(type) {
	case []string:
		for _, s := range x {
			out[strings.TrimSpace(s)] = true
		}
	case []int:
		for _, n := range x {
			out[strconv.Itoa(n)] = true
		}
	}
	return out
}

func idStr(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func (c *Ctx) taskFormPage(values map[string]any, task Row, errs map[string][]string, status int) {
	title, action := "وظیفه‌ی جدید", "/tasks"
	var t any
	if task != nil {
		title, action, t = "ویرایش وظیفه", fmt.Sprintf("/tasks/%d", task.I("id")), task
	}
	if errs == nil {
		errs = map[string][]string{}
	}
	c.RenderStatus(status, "task_form", map[string]any{"title": title, "active": "tasks", "v": values, "task": t, "errors": errs, "action": action,
		"daySet": strSet(values["repeat_days"]), "categories": CategoriesList(c.S, c.UID()), "projects": ProjectsAll(c.S, c.UID())})
}

func (c *Ctx) formCategory() map[string]any {
	return map[string]any{"name": clip(c.FormGet("name"), 40), "icon": clip(c.FormGet("icon"), 8), "color": clip(c.FormGet("color"), 7), "description": clip(c.FormGet("description"), 200)}
}

func (c *Ctx) categoriesPage(editID int, errs []string, v map[string]any, status int) {
	cats := CategoriesList(c.S, c.UID())
	var editing Row
	for _, r := range cats {
		if editID != 0 && r.I("id") == editID {
			editing = r
		}
	}
	form := v
	action := "/categories"
	var ed any
	if editing != nil {
		ed = editing
		action = fmt.Sprintf("/categories/%d", editing.I("id"))
		if len(errs) == 0 {
			form = map[string]any{"name": editing.S("name"), "icon": editing.S("icon"), "color": editing.S("color"), "description": editing.S("description")}
		}
	}
	if errs == nil {
		errs = []string{}
	}
	c.RenderStatus(status, "categories", map[string]any{"title": "دسته‌بندی‌ها", "active": "categories", "categories": cats, "editing": ed,
		"errors": errs, "form": form, "action": action, "formColor": strings.ToLower(Str(form["color"]))})
}

func (c *Ctx) formHabit() map[string]any {
	days := c.FormList("days")
	if days == nil {
		days = []string{}
	}
	return map[string]any{"name": clip(c.FormGet("name"), 60), "icon": clip(c.FormGet("icon"), 8), "color": clip(c.FormGet("color"), 7),
		"goal_type": clip(c.FormGet("goal_type"), 6), "goal_count": clip(c.FormGet("goal_count"), 2), "days": days, "remind_time": clip(c.FormGet("remind_time"), 8)}
}

var habitIcons = []string{"✅", "📖", "🏃", "💧", "🌐", "💻", "😴", "🧘", "🍎", "✍️", "🎵", "🚭"}

func (c *Ctx) habitsPage(editID int, errs []string, values map[string]any, status int) {
	period := 7
	if c.QInt("period", 7) == 30 {
		period = 30
	}
	habits := HabitsOverview(c.S, c.UID())
	var editing Row
	for _, h := range habits {
		if editID != 0 && h.I("id") == editID {
			editing = h
		}
	}
	f := values
	action := "/habits"
	var ed any
	if editing != nil {
		ed = editing
		action = fmt.Sprintf("/habits/%d", editing.I("id"))
	}
	if f == nil {
		if editing != nil {
			f = map[string]any{"name": editing.S("name"), "icon": editing.S("icon"), "color": editing.S("color"), "goal_type": editing.S("goal_type"),
				"goal_count": editing.S("goal_count"), "days": editing["day_list"], "remind_time": editing.S("remind_time")}
		} else {
			f = map[string]any{"name": "", "icon": "✅", "color": "#22d3ee", "goal_type": "daily", "goal_count": "3",
				"days": []string{"0", "1", "2", "3", "4", "5", "6"}, "remind_time": ""}
		}
	}
	if errs == nil {
		errs = []string{}
	}
	c.RenderStatus(status, "habits", map[string]any{"title": "عادت‌ها", "active": "habits", "habits": habits, "report": HabitsReport(c.S, c.UID(), period),
		"period": period, "editing": ed, "errors": errs, "f": f, "action": action, "daySet": strSet(f["days"]), "today_iso": c.S.Today(),
		"habitIcons": habitIcons, "fColor": strings.ToLower(Str(f["color"])), "weekdaysList": Weekdays})
}

func (a *App) routesWork() {
	// ---- tasks
	a.handle("GET /tasks", func(c *Ctx) {
		st := clip(c.Arg("status"), 12)
		if st != "open" && !ValidStatus(st) {
			st = ""
		}
		srt := clip(c.Arg("sort"), 10)
		if _, ok := Sorts[srt]; !ok {
			srt = "smart"
		}
		pr := c.QInt("priority")
		if !ValidPriority(pr) {
			pr = 0
		}
		f := map[string]any{"q": clip(c.Arg("q"), 100), "category_id": c.QInt("category"), "priority": pr, "status": st,
			"project_id": c.QInt("project"), "overdue": c.Arg("overdue") == "1"}
		res := TaskListing(c.S, c.UID(), f, srt, c.QInt("page", 1))
		hasFilter := f["q"] != "" || f["category_id"] != 0 || pr != 0 || st != "" || f["project_id"] != 0 || f["overdue"] == true
		overdue := ""
		if f["overdue"] == true {
			overdue = "1"
		}
		keep := func(page int) string {
			sortKey := srt
			if sortKey == "smart" {
				sortKey = ""
			}
			return URL("tasks", "page", page, "q", f["q"], "category", idStr(f["category_id"].(int)), "priority", idStr(pr), "status", st,
				"project", idStr(f["project_id"].(int)), "overdue", overdue, "sort", sortKey)
		}
		page := Int(res["page"])
		c.Render("tasks", map[string]any{"title": "وظایف", "active": "tasks", "res": res, "f": f, "sort": srt, "hasFilter": hasFilter,
			"prevURL": keep(page - 1), "nextURL": keep(page + 1),
			"sorts":      [][2]string{{"smart", "مرتب‌سازی هوشمند"}, {"priority", "بر اساس اولویت"}, {"due", "سررسید (نزدیک‌ترین)"}, {"due_desc", "سررسید (دورترین)"}, {"created", "جدیدترین"}},
			"categories": CategoriesList(c.S, c.UID()), "projects": ProjectsAll(c.S, c.UID())})
	})

	a.handle("GET /tasks/new", func(c *Ctx) {
		due := clip(c.Arg("due"), 12)
		c.taskFormPage(map[string]any{"title": "", "description": "", "category_id": idStr(c.QInt("category")), "project_id": idStr(c.QInt("project")),
			"priority": "3", "status": "todo", "start": "", "due": due, "start_time": "", "duration": "", "progress": "0",
			"remind_before": AllSettings(c.S, c.UID())["default_remind"], "repeat_type": "none", "repeat_every": "1", "repeat_days": []string{}, "repeat_until": ""}, nil, nil, 200)
	})

	a.handle("POST /tasks", func(c *Ctx) {
		full := c.FormGet("full")
		if full == "" {
			full = "1"
		}
		_, err := TaskCreate(c.S, c.UID(), c.formTask())
		if err != nil {
			v, ok := err.(*ValidationError)
			if !ok {
				panic(err)
			}
			if full == "1" {
				c.taskFormPage(c.formTask(), nil, v.Errors, 422)
				return
			}
			c.Flash(strings.Join(v.Messages(), " "), "error")
			c.Back("")
			return
		}
		c.Flash("وظیفه اضافه شد.")
		if full == "1" {
			c.Redirect(URL("tasks"))
		} else {
			c.Back("")
		}
	})

	a.handle("GET /tasks/{tid}/edit", func(c *Ctx) {
		t, err := TaskGet(c.S, c.UID(), c.PathInt("tid"))
		Must(err)
		rd := []string{}
		if t.S("repeat_days") != "" {
			rd = strings.Split(t.S("repeat_days"), ",")
		}
		remind := ""
		if t["remind_before"] != nil {
			remind = t.S("remind_before")
		}
		dur := ""
		if t.I("duration_min") != 0 {
			dur = t.S("duration_min")
		}
		c.taskFormPage(map[string]any{"title": t.S("title"), "description": t.S("description"), "category_id": idStr(t.I("category_id")),
			"project_id": idStr(t.I("project_id")), "priority": t.S("priority"), "status": t.S("status"), "start": Jdate(t.S("start_date")),
			"due": Jdate(t.S("due_date")), "start_time": t.S("start_time"), "duration": dur, "progress": t.S("progress"), "remind_before": remind,
			"repeat_type": t.S("repeat_type"), "repeat_every": t.S("repeat_every"), "repeat_days": rd, "repeat_until": Jdate(t.S("repeat_until"))}, t, nil, 200)
	})

	a.handle("POST /tasks/{tid}", func(c *Ctx) {
		tid := c.PathInt("tid")
		if err := TaskEdit(c.S, c.UID(), tid, c.formTask()); err != nil {
			v, ok := err.(*ValidationError)
			if !ok {
				panic(err)
			}
			t, e2 := TaskGet(c.S, c.UID(), tid)
			Must(e2)
			c.taskFormPage(c.formTask(), t, v.Errors, 422)
			return
		}
		c.Flash("تغییرات ذخیره شد.")
		c.Redirect(URL("tasks"))
	})

	validationFlash := func(c *Ctx, err error) {
		if err == nil {
			return
		}
		v, ok := err.(*ValidationError)
		if !ok {
			panic(err)
		}
		c.Flash(strings.Join(v.Messages(), " "), "error")
	}
	a.handle("POST /tasks/{tid}/status", func(c *Ctx) {
		validationFlash(c, TaskSetStatus(c.S, c.UID(), c.PathInt("tid"), clip(c.FormGet("status"), 12)))
		c.Back("")
	})
	a.handle("POST /tasks/{tid}/toggle", func(c *Ctx) {
		Must(TaskToggle(c.S, c.UID(), c.PathInt("tid")))
		c.Back("")
	})
	a.handle("POST /tasks/{tid}/today", func(c *Ctx) {
		err := TaskScheduleToday(c.S, c.UID(), c.PathInt("tid"))
		if err == nil {
			c.Flash("کار به برنامه‌ی امروز اضافه شد.")
		}
		validationFlash(c, err)
		c.Back("")
	})
	a.handle("POST /tasks/{tid}/move", func(c *Ctx) {
		if err := TaskMove(c.S, c.UID(), c.PathInt("tid"), clip(c.FormGet("date"), 10)); err != nil {
			v, ok := err.(*ValidationError)
			if !ok {
				panic(err)
			}
			c.JSON(422, map[string]any{"ok": false, "error": strings.Join(v.Messages(), " ")})
			return
		}
		c.JSON(200, map[string]any{"ok": true})
	})
	a.handle("POST /tasks/{tid}/delete", func(c *Ctx) {
		Must(TaskDelete(c.S, c.UID(), c.PathInt("tid")))
		c.Flash("وظیفه حذف شد.")
		c.Back("tasks")
	})

	// ---- projects
	a.handle("GET /projects", func(c *Ctx) {
		c.Render("projects", map[string]any{"title": "پروژه‌ها", "active": "projects", "projects": ProjectsWithProgress(c.S, c.UID())})
	})
	a.handle("POST /projects", func(c *Ctx) {
		_, err := ProjectCreate(c.S, c.UID(), c.FormGet("name"))
		if err == nil {
			c.Flash("پروژه ساخته شد.")
		}
		validationFlash(c, err)
		c.Redirect(URL("projects"))
	})
	a.handle("GET /projects/{pid}", func(c *Ctx) {
		pid := c.PathInt("pid")
		p, err := ProjectGet(c.S, c.UID(), pid)
		Must(err)
		tasks := TasksForProject(c.S, c.UID(), pid)
		done, counted := 0, 0
		for _, t := range tasks {
			if t.S("status") == "completed" {
				done++
			}
			if t.S("status") != "cancelled" {
				counted++
			}
		}
		pct := 0
		if counted > 0 {
			pct = pyRound(float64(done) * 100 / float64(counted))
		}
		c.Render("project", map[string]any{"title": p.S("name"), "active": "projects", "project": p, "tasks": tasks,
			"categories": CategoriesList(c.S, c.UID()), "done": done, "counted": counted, "pct": pct})
	})
	a.handle("POST /projects/{pid}/delete", func(c *Ctx) {
		Must(ProjectDelete(c.S, c.UID(), c.PathInt("pid")))
		c.Flash("پروژه حذف شد.")
		c.Redirect(URL("projects"))
	})

	// ---- categories
	a.handle("GET /categories", func(c *Ctx) {
		c.categoriesPage(c.QInt("edit"), nil, map[string]any{"name": "", "icon": "📌", "color": "#3b82f6", "description": ""}, 200)
	})
	catErr := func(c *Ctx, id int, err error, f map[string]any) bool {
		switch e := err.(type) {
		case nil:
			return false
		case *ValidationError:
			c.categoriesPage(id, e.Messages(), f, 422)
		case *ConflictError:
			c.categoriesPage(id, []string{e.Msg}, f, 409)
		default:
			panic(err)
		}
		return true
	}
	a.handle("POST /categories", func(c *Ctx) {
		f := c.formCategory()
		_, err := CategoryCreate(c.S, c.UID(), f)
		if catErr(c, 0, err, f) {
			return
		}
		c.Flash("دسته‌بندی ساخته شد.")
		c.Redirect(URL("categories"))
	})
	a.handle("POST /categories/{cid}", func(c *Ctx) {
		cid := c.PathInt("cid")
		f := c.formCategory()
		if catErr(c, cid, CategoryUpdate(c.S, c.UID(), cid, f), f) {
			return
		}
		c.Flash("دسته‌بندی ذخیره شد.")
		c.Redirect(URL("categories"))
	})
	a.handle("POST /categories/{cid}/delete", func(c *Ctx) {
		Must(CategoryDelete(c.S, c.UID(), c.PathInt("cid")))
		c.Flash("دسته‌بندی حذف شد. کارهای آن بدون دسته باقی ماندند.")
		c.Redirect(URL("categories"))
	})
	a.handle("POST /categories/{cid}/move", func(c *Ctx) {
		d := 1
		if c.FormGet("dir") == "up" {
			d = -1
		}
		Must(CategoryMove(c.S, c.UID(), c.PathInt("cid"), d))
		c.Redirect(URL("categories"))
	})

	// ---- calendar
	a.handle("GET /calendar", func(c *Ctx) {
		cal := CalendarBuild(c.S, c.UID(), clip(c.Arg("view"), 6), clip(c.Arg("date"), 10))
		ids := cal["conflictIds"].(map[int]bool)
		cids := map[string]bool{}
		for id := range ids {
			cids[strconv.Itoa(id)] = true
		}
		pairs := cal["conflicts"].([][2]Row)
		head := pairs
		if len(head) > 3 {
			head = head[:3]
		}
		var dayTasks []Row
		if cal["view"] == "day" {
			if days := cal["days"].([]map[string]any); len(days) > 0 {
				dayTasks = append(dayTasks, days[0]["tasks"].([]Row)...)
				sort.SliceStable(dayTasks, func(i, j int) bool { return dayTasks[i].I("priority") < dayTasks[j].I("priority") })
				sort.SliceStable(dayTasks, func(i, j int) bool {
					a, b := dayTasks[i].S("start_time"), dayTasks[j].S("start_time")
					if a == "" || b == "" {
						return a != "" && b == ""
					}
					return a < b
				})
			}
		}
		c.Render("calendar", map[string]any{"title": "تقویم", "active": "calendar", "c": cal, "cids": cids, "conflictCount": len(pairs),
			"conflictsHead": head, "dayTasks": dayTasks,
			"views": [][2]string{{"day", "روز"}, {"week", "هفته"}, {"month", "ماه"}}})
	})

	// ---- habits
	a.handle("GET /habits", func(c *Ctx) { c.habitsPage(c.QInt("edit"), nil, nil, 200) })
	a.handle("POST /habits", func(c *Ctx) {
		f := c.formHabit()
		if _, err := HabitCreate(c.S, c.UID(), f); err != nil {
			v, ok := err.(*ValidationError)
			if !ok {
				panic(err)
			}
			c.habitsPage(0, v.Messages(), f, 422)
			return
		}
		c.Flash("عادت جدید ساخته شد.")
		c.Redirect(URL("habits"))
	})
	a.handle("POST /habits/{hid}", func(c *Ctx) {
		hid := c.PathInt("hid")
		f := c.formHabit()
		if err := HabitUpdate(c.S, c.UID(), hid, f); err != nil {
			v, ok := err.(*ValidationError)
			if !ok {
				panic(err)
			}
			c.habitsPage(hid, v.Messages(), f, 422)
			return
		}
		c.Flash("عادت ذخیره شد.")
		c.Redirect(URL("habits"))
	})
	a.handle("POST /habits/{hid}/delete", func(c *Ctx) {
		Must(HabitDelete(c.S, c.UID(), c.PathInt("hid")))
		c.Flash("عادت حذف شد.")
		c.Redirect(URL("habits"))
	})
	a.handle("POST /habits/{hid}/toggle", func(c *Ctx) {
		d := clip(c.FormGet("date"), 10)
		if d == "" {
			d = c.S.Today()
		}
		_, err := HabitToggle(c.S, c.UID(), c.PathInt("hid"), d)
		validationFlash(c, err)
		c.Back("habits")
	})

	// ---- finance
	a.handle("GET /finance", func(c *Ctx) {
		t := clip(c.Arg("type"), 8)
		if t != "income" && t != "expense" {
			t = ""
		}
		f := FinMonth(c.S, c.UID(), MonthKey(c.S, clip(c.Arg("m"), 7)), t, c.QInt("page", 1))
		c.Render("finance", map[string]any{"title": "مدیریت مالی", "active": "finance", "f": f, "type": t})
	})
	a.handle("POST /finance/transactions", func(c *Ctx) {
		c.Guard("تراکنش ثبت شد.", func() error {
			_, err := FinAddTransaction(c.S, c.UID(), map[string]any{"type": clip(c.FormGet("type"), 8), "amount": clip(c.FormGet("amount"), 20),
				"date": clip(c.FormGet("date"), 12), "category_id": c.FormGet("category_id"), "note": clip(c.FormGet("note"), 200)})
			return err
		}, "finance")
	})
	a.handle("POST /finance/transactions/{i}/delete", func(c *Ctx) {
		c.Guard("تراکنش حذف شد.", func() error { return FinDeleteTransaction(c.S, c.UID(), c.PathInt("i")) }, "finance")
	})
	a.handle("POST /finance/categories", func(c *Ctx) {
		c.Guard("دسته‌بندی اضافه شد.", func() error {
			return FinAddCategory(c.S, c.UID(), clip(c.FormGet("name"), 40), clip(c.FormGet("type"), 8), clip(c.FormGet("color"), 7))
		}, "finance")
	})
	a.handle("POST /finance/categories/{i}/delete", func(c *Ctx) {
		c.Guard("دسته‌بندی حذف شد.", func() error { return FinDeleteCategory(c.S, c.UID(), c.PathInt("i")) }, "finance")
	})
	a.handle("POST /finance/budgets", func(c *Ctx) {
		cid, _ := strconv.Atoi(c.FormGet("category_id"))
		c.Guard("بودجه ذخیره شد.", func() error {
			return FinSetBudget(c.S, c.UID(), cid, clip(c.FormGet("month"), 7), clip(c.FormGet("amount"), 20))
		}, "finance")
	})
	a.handle("POST /finance/budgets/{i}/delete", func(c *Ctx) {
		c.Guard("بودجه حذف شد.", func() error { return FinDeleteBudget(c.S, c.UID(), c.PathInt("i")) }, "finance")
	})

	// ---- assistant
	assistantPage := func(c *Ctx, answer, aiError string, status int) {
		c.RenderStatus(status, "assistant", map[string]any{"title": "دستیار هوشمند", "active": "assistant", "a": AssistantAnalyze(c.S, c.UID()),
			"aiConfigured": AiConfigured(), "answer": answer, "aiError": aiError, "question": clip(c.FormGet("question"), 500)})
	}
	a.handle("GET /assistant", func(c *Ctx) { assistantPage(c, "", "", 200) })
	a.handle("POST /assistant/ask", func(c *Ctx) {
		answer, err := AssistantAsk(c.S, c.UID(), clip(c.FormGet("question"), 500))
		switch e := err.(type) {
		case nil:
			assistantPage(c, answer, "", 200)
		case *ValidationError:
			assistantPage(c, "", strings.Join(e.Messages(), " "), 422)
		case *AuthError:
			assistantPage(c, "", e.Msg, e.Status)
		default:
			panic(err)
		}
	})
	a.handle("POST /assistant/apply", func(c *Ctx) {
		n := AssistantApply(c.S, c.UID(), c.FormList("apply"))
		if n > 0 {
			c.Flash(Fa(n) + " پیشنهاد اعمال شد.")
		} else {
			c.Flash("هیچ پیشنهادی انتخاب نشده بود.", "error")
		}
		c.Redirect(URL("assistant"))
	})
}
