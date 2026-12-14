package planner

import (
	"net/http"
	"strconv"
	"strings"
)

func (c *Ctx) userForm() map[string]string {
	return map[string]string{
		"username":  clip(strings.TrimSpace(c.FormGet("username")), 100),
		"email":     clip(strings.ToLower(strings.TrimSpace(c.FormGet("email"))), 300),
		"full_name": clip(strings.TrimSpace(c.FormGet("full_name")), 60),
	}
}

func (a *App) routesAccount() {
	// ---- guests
	a.handle("GET /login", func(c *Ctx) {
		nxt := SafeNext(c.Arg("next"), "/")
		if c.User != nil {
			c.Redirect(nxt)
			return
		}
		c.Render("login", map[string]any{"title": "ورود", "errors": []string{}, "login": "", "next": nxt})
	}, Guest)

	a.handle("POST /login", func(c *Ctx) {
		nxt := SafeNext(c.FormGet("next"), "/")
		login := clip(strings.TrimSpace(c.FormGet("login")), 254)
		user, err := AttemptLogin(c.S, login, c.FormGet("password"))
		if err != nil {
			ae, ok := err.(*AuthError)
			if !ok {
				panic(err)
			}
			c.RenderStatus(ae.Status, "login", map[string]any{"title": "ورود", "errors": []string{ae.Msg}, "login": login, "next": nxt})
			return
		}
		c.SignIn(user)
		msg := "خوش آمدی"
		if n := user.S("full_name"); n != "" {
			msg += "، " + n
		}
		c.Flash(msg + "!")
		c.Redirect(nxt)
	}, Guest)

	regPage := func(c *Ctx, status int, errs []string, v map[string]string) {
		c.RenderStatus(status, "register", map[string]any{"title": "ثبت‌نام", "errors": errs, "v": v, "maxPw": MaxPwBytes})
	}
	a.handle("GET /register", func(c *Ctx) {
		if c.User != nil {
			c.Redirect("/")
			return
		}
		regPage(c, 200, []string{}, map[string]string{"username": "", "email": "", "full_name": ""})
	}, Guest)

	a.handle("POST /register", func(c *Ctx) {
		v := c.userForm()
		form := map[string]string{"username": v["username"], "email": v["email"], "full_name": v["full_name"],
			"password": c.FormGet("password"), "password2": c.FormGet("password2")}
		user, claimed, err := Register(c.S, form)
		if err != nil {
			switch e := err.(type) {
			case *ValidationError:
				regPage(c, 422, e.Messages(), v)
			case *ConflictError:
				regPage(c, 409, []string{e.Msg}, v)
			case *AuthError:
				regPage(c, e.Status, []string{e.Msg}, v)
			default:
				panic(err)
			}
			return
		}
		c.SignIn(user)
		c.Flash("حساب ساخته شد. خوش آمدی!")
		if claimed {
			c.Flash("کارها و پروژه‌های قبلی سایت به حساب تو منتقل شد.")
		}
		c.Redirect("/")
	}, Guest)

	a.handle("POST /logout", func(c *Ctx) {
		if c.User != nil {
			LogActivity(c.S, c.UID(), "logout", "خروج از حساب")
		}
		c.SignOut()
		c.Flash("از حساب خارج شدی.")
		c.Redirect(URL("login"))
	}, Guest)

	// ---- dashboard / panel
	a.handle("GET /{$}", func(c *Ctx) {
		d := DashboardBuild(c.S, c.UID(), c.User)
		cids := map[string]bool{}
		if ids, ok := d["conflictIds"].(map[int]bool); ok {
			for id := range ids {
				cids[strconv.Itoa(id)] = true
			}
		}
		c.Render("dashboard", map[string]any{"title": "داشبورد", "active": "dashboard", "d": d, "cids": cids})
	})
	a.handle("GET /panel", func(c *Ctx) {
		all := c.HasArg("all")
		c.Render("panel", map[string]any{"title": "پنل کاربری", "active": "account", "showAll": all, "p": OverviewPanel(c.S, c.UID(), all)})
	})

	// ---- notifications
	a.handle("GET /notifications", func(c *Ctx) {
		RemindersScan(c.S, c.UID())
		c.Unread = NotesUnreadCount(c.S, c.UID())
		c.Render("notifications", map[string]any{"title": "یادآوری‌ها", "active": "notifications", "items": NotesRecent(c.S, c.UID(), 100)})
	})
	a.handle("GET /notifications/poll", func(c *Ctx) {
		RemindersScan(c.S, c.UID())
		items := []map[string]any{}
		for _, n := range NotesUnread(c.S, c.UID(), 8) {
			items = append(items, map[string]any{"id": n.I("id"), "kind": n.S("kind"), "title": n.S("title"), "body": n.S("body"),
				"url": "/notifications/" + n.S("id") + "/open"})
		}
		c.JSON(200, map[string]any{"unread": NotesUnreadCount(c.S, c.UID()), "items": items})
	})
	openNote := func(c *Ctx) {
		link, found := NoteOpen(c.S, c.UID(), c.PathInt("nid"))
		if !found || link == "" {
			c.Redirect(URL("notifications"))
			return
		}
		c.Redirect(SafeNext("/"+strings.TrimLeft(link, "/"), URL("notifications")))
	}
	a.handle("GET /notifications/{nid}/open", openNote)
	a.handle("POST /notifications/{nid}/open", openNote)
	a.handle("POST /notifications/read-all", func(c *Ctx) {
		NotesMarkAllRead(c.S, c.UID())
		c.Redirect(URL("notifications"))
	})
	a.handle("POST /notifications/clear", func(c *Ctx) {
		NotesClearRead(c.S, c.UID())
		c.Flash("اعلان‌های خوانده‌شده پاک شد.")
		c.Redirect(URL("notifications"))
	})

	a.handle("GET /analytics", func(c *Ctx) {
		c.Render("analytics", map[string]any{"title": "گزارش‌ها", "active": "analytics", "r": AnalyticsReport(c.S, c.UID())})
	})

	// ---- settings
	settingsPage := func(c *Ctx, errs []string, status int) {
		current := c.Prefs["timezone"]
		if current == "" {
			current = "Asia/Tehran"
		}
		zones := append([]string{}, CommonZones...)
		found := false
		for _, z := range zones {
			if z == current {
				found = true
			}
		}
		if !found {
			zones = append([]string{current}, zones...)
		}
		c.RenderStatus(status, "settings", map[string]any{"title": "تنظیمات", "active": "settings", "zones": zones, "currentZone": current, "errors": errs})
	}
	a.handle("GET /settings", func(c *Ctx) { settingsPage(c, []string{}, 200) })
	a.handle("POST /settings", func(c *Ctx) {
		if err := SaveSettings(c.S, c.UID(), c.Form()); err != nil {
			v, ok := err.(*ValidationError)
			if !ok {
				panic(err)
			}
			settingsPage(c, v.Messages(), 422)
			return
		}
		LogActivity(c.S, c.UID(), "settings", "")
		c.Flash("تنظیمات ذخیره شد.")
		c.Redirect(URL("settings"))
	})
	a.handle("POST /settings/avatar", func(c *Ctx) {
		_, fh, _ := c.R.FormFile("avatar")
		if err := SaveAvatar(c.S, c.User, fh); err != nil {
			v, ok := err.(*ValidationError)
			if !ok {
				panic(err)
			}
			settingsPage(c, v.Messages(), 422)
			return
		}
		LogActivity(c.S, c.UID(), "avatar", "")
		c.Flash("تصویر پروفایل ذخیره شد.")
		c.Redirect(URL("settings"))
	})
	a.handle("POST /settings/avatar/delete", func(c *Ctx) {
		RemoveAvatar(c.S, c.User)
		c.Flash("تصویر پروفایل حذف شد.")
		c.Redirect(URL("settings"))
	})
	a.handle("GET /avatar", func(c *Ctx) {
		p := AvatarPath(c.User)
		if p == "" {
			panic(&NotFound{})
		}
		mime := map[string]string{".jpg": "image/jpeg", ".png": "image/png", ".webp": "image/webp"}[strings.ToLower(p[strings.LastIndex(p, "."):])]
		c.finishSession()
		c.W.Header().Set("Content-Type", mime)
		c.W.Header().Set("Cache-Control", "private, max-age=3600")
		http.ServeFile(c.W, c.R, p)
		c.committed = true
	})

	// ---- profile
	profilePage := func(c *Ctx, v map[string]string, errs map[string][]string, status int) {
		if v == nil {
			v = map[string]string{"username": c.User.S("username"), "email": c.User.S("email"), "full_name": c.User.S("full_name")}
		}
		e := map[string][]string{"profile": {}, "password": {}, "delete": {}}
		for k, m := range errs {
			e[k] = m
		}
		c.RenderStatus(status, "profile", map[string]any{"title": "پروفایل", "active": "account", "v": v, "maxPw": MaxPwBytes, "errors": e})
	}
	a.handle("GET /profile", func(c *Ctx) { profilePage(c, nil, nil, 200) })
	a.handle("POST /profile", func(c *Ctx) {
		v := c.userForm()
		form := map[string]string{"username": v["username"], "email": v["email"], "full_name": v["full_name"], "current_password": c.FormGet("current_password")}
		if err := UpdateProfile(c.S, c.User, form); err != nil {
			switch e := err.(type) {
			case *ValidationError:
				profilePage(c, v, map[string][]string{"profile": e.Messages()}, 422)
			case *ConflictError:
				profilePage(c, v, map[string][]string{"profile": {e.Msg}}, 409)
			default:
				panic(err)
			}
			return
		}
		c.Flash("پروفایل ذخیره شد.")
		c.Redirect(URL("profile"))
	})
	a.handle("POST /profile/password", func(c *Ctx) {
		form := map[string]string{"current_password": c.FormGet("current_password"), "new_password": c.FormGet("new_password"), "new_password2": c.FormGet("new_password2")}
		version, err := ChangePassword(c.S, c.User, form)
		if err != nil {
			v, ok := err.(*ValidationError)
			if !ok {
				panic(err)
			}
			profilePage(c, nil, map[string][]string{"password": v.Messages()}, 422)
			return
		}
		keep := c.CSRF()
		*c.Sess = Session{UID: c.UID(), AV: version, CSRF: keep}
		c.Flash("رمز عبور تغییر کرد. نشست‌های دیگر این حساب بسته شدند.")
		c.Redirect(URL("profile"))
	})
	a.handle("POST /profile/delete", func(c *Ctx) {
		if err := DeleteAccount(c.S, c.User, c.FormGet("current_password"), c.FormGet("confirm") != ""); err != nil {
			v, ok := err.(*ValidationError)
			if !ok {
				panic(err)
			}
			profilePage(c, nil, map[string][]string{"delete": v.Messages()}, 422)
			return
		}
		c.SignOut()
		c.Flash("حساب و همه‌ی اطلاعات آن حذف شد.")
		c.Redirect(URL("register"))
	})
}
