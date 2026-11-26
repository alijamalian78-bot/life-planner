"""Life Planner (Flask + SQLite). Persian / Jalali life management site: tasks, calendar, habits, finance, reminders."""
import os
import secrets
from datetime import timedelta
from urllib.parse import urlencode

from flask import (Flask, abort, g, jsonify, make_response, redirect, render_template, request, send_file, session)

import core
import db
import domain as dm
import lib
from core import AppError, AuthError, ConflictError, NotFound, ValidationError

CSP = ("default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; "
       "font-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
GUEST_ENDPOINTS = {"login", "login_post", "register", "register_post", "logout", "static", "healthz"}


def _secret_key() -> str:
    env = os.environ.get("SECRET_KEY")
    if env:
        return env
    f = db.data_dir() / "secret.key"           # generated once, kept next to the database
    if not f.exists():
        f.write_text(secrets.token_hex(32))
    return f.read_text().strip()


def safe_next(target, fallback="/"):
    t = (target or "").strip()
    if t.startswith("/") and not t.startswith("//") and "\\" not in t and "\n" not in t and "\r" not in t:
        return t
    return fallback


def url(path="", **params):
    p = "/" + str(path).lstrip("/")
    params = {k: v for k, v in params.items() if v not in (None, "")}
    return p + ("?" + urlencode(params) if params else "")


def create_app(test_config=None):
    app = Flask(__name__)
    app.config.update(SECRET_KEY=_secret_key(), SESSION_COOKIE_HTTPONLY=True, SESSION_COOKIE_SAMESITE="Lax",
                      PERMANENT_SESSION_LIFETIME=timedelta(hours=8), MAX_CONTENT_LENGTH=3 * 1024 * 1024,
                      TEMPLATES_AUTO_RELOAD=False)
    if test_config:
        app.config.update(test_config)
    app.teardown_appcontext(db.close_db)
    db.init_db()
    register_template_helpers(app)
    register_hooks(app)
    register_routes(app)
    return app


# ============================================================================= template helpers
ICONS = {
    "home": '<path d="M3 11l9-8 9 8"/><path d="M5 10v10h14V10"/><path d="M10 20v-6h4v6"/>',
    "tasks": '<path d="M9 6h11M9 12h11M9 18h11"/><path d="M3.5 6l1.5 1.5L7.5 5M3.5 12l1.5 1.5L7.5 11M3.5 18l1.5 1.5L7.5 17"/>',
    "calendar": '<rect x="3" y="5" width="18" height="16" rx="3"/><path d="M8 3v4M16 3v4M3 10h18"/>',
    "habit": '<path d="M21 12a9 9 0 1 1-3-6.7"/><path d="M21 4v5h-5"/><path d="M8.5 12.5l2.5 2.5 4.5-5"/>',
    "folder": '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
    "tag": '<path d="M3 12V4h8l10 10-8 8z"/><circle cx="7.5" cy="8.5" r="1.3"/>',
    "chart": '<path d="M4 20V10M10 20V4M16 20v-7M22 20H2"/>',
    "wallet": '<path d="M3 7a2 2 0 0 1 2-2h13v4"/><rect x="3" y="7" width="18" height="13" rx="3"/><circle cx="16.5" cy="13.5" r="1.2"/>',
    "sparkle": '<path d="M12 3l1.8 5.2L19 10l-5.2 1.8L12 17l-1.8-5.2L5 10l5.2-1.8z"/><path d="M19 16l.8 2.2L22 19l-2.2.8L19 22l-.8-2.2L16 19l2.2-.8z"/>',
    "bell": '<path d="M6 9a6 6 0 0 1 12 0c0 6 2 7 2 7H4s2-1 2-7z"/><path d="M10 20a2 2 0 0 0 4 0"/>',
    "settings": '<circle cx="12" cy="12" r="3"/><path d="M19 12a7 7 0 0 0-.1-1.2l2-1.5-2-3.4-2.3.9a7 7 0 0 0-2-1.2L14.2 3h-4l-.4 2.6a7 7 0 0 0-2 1.2l-2.3-.9-2 3.4 2 1.5A7 7 0 0 0 5 12c0 .4 0 .8.1 1.2l-2 1.5 2 3.4 2.3-.9a7 7 0 0 0 2 1.2l.4 2.6h4l.4-2.6a7 7 0 0 0 2-1.2l2.3.9 2-3.4-2-1.5c.1-.4.1-.8.1-1.2z"/>',
    "user": '<circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/>',
    "plus": '<path d="M12 5v14M5 12h14"/>',
    "menu": '<path d="M4 7h16M4 12h16M4 17h16"/>',
    "check": '<path d="M5 12.5l4.5 4.5L19 7.5"/>',
    "edit": '<path d="M4 20h4L19 9l-4-4L4 16z"/><path d="M13.5 6.5l4 4"/>',
    "trash": '<path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v6M14 11v6"/>',
    "clock": '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
    "alert": '<path d="M12 3l10 18H2z"/><path d="M12 10v5M12 18v.5"/>',
    "logout": '<path d="M10 4H5v16h5"/><path d="M15 8l4 4-4 4M19 12H9"/>',
    "repeat": '<path d="M17 3l3 3-3 3"/><path d="M4 11V9a3 3 0 0 1 3-3h13"/><path d="M7 21l-3-3 3-3"/><path d="M20 13v2a3 3 0 0 1-3 3H4"/>',
}


def register_template_helpers(app):
    from markupsafe import Markup

    def icon(name, size=20):
        return Markup(f'<svg class="ico" viewBox="0 0 24 24" width="{size}" height="{size}" fill="none" stroke="currentColor" '
                      f'stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">{ICONS.get(name, "")}</svg>')

    def asset(path):
        f = os.path.join(app.static_folder, path)
        v = f"?v={int(os.path.getmtime(f))}" if os.path.isfile(f) else ""
        return "/static/" + path + v

    def current_uri():
        return request.full_path.rstrip("?") if request else "/"

    app.jinja_env.globals.update(
        icon=icon, asset=asset, url=url, fa=lib.fa, jdate=lib.jdate, jdatetime=lib.jdatetime, money=lib.money, clock=lib.clock,
        duration=lib.duration, csrf_token=core.csrf_token, current_uri=current_uri, PRIORITIES=lib.PRIORITIES,
        STATUSES=lib.STATUSES, ICONS=lib.ICONS, COLORS=lib.COLORS, MONTHS=lib.MONTHS, WEEKDAYS=lib.WEEKDAYS,
        REPEAT_TYPES=lib.REPEAT_TYPES, REMINDERS=core.REMINDERS, ACTIVITY_LABELS=core.ACTIVITY_LABELS,
        chart_bars=lib.chart_bars, chart_donut=lib.chart_donut, chart_line=lib.chart_line,
        today=lib.today, add_days=lib.add_days, jmonth_name=lambda iso: lib.MONTHS[lib.from_iso(iso)[1] - 1])
    app.jinja_env.filters["fa"] = lib.fa
    app.jinja_env.globals["jday"] = lambda iso: lib.fa(lib.from_iso(iso)[2])

    @app.context_processor
    def accent_colors():
        """Per-device accent colour (cookie set by app.js). Only a validated #rrggbb is ever printed."""
        c = request.cookies.get("pl_accent", "") if request else ""
        if not lib.valid_color(c):
            return {"accent": "", "on_accent": ""}
        r, gr, b = int(c[1:3], 16), int(c[3:5], 16), int(c[5:7], 16)
        return {"accent": c, "on_accent": "#06101f" if (0.299 * r + 0.587 * gr + 0.114 * b) > 150 else "#ffffff"}


# ============================================================================= request hooks
def register_hooks(app):
    @app.before_request
    def load_user():
        g.user = None
        g.prefs = dict(core.SETTING_DEFAULTS)
        g.unread = 0
        uid = session.get("uid")
        if uid:
            u = core.get_user(uid)
            if u is None or u["auth_version"] != session.get("av"):
                for k in ("uid", "av"):
                    session.pop(k, None)
            else:
                g.user = dict(u)
                g.prefs = core.all_settings(uid)
                lib.set_tz(g.prefs["timezone"])
                core.ensure_default_categories(uid)
                g.unread = dm.notes_unread_count(uid)
        if g.user is None:
            lib.set_tz("")
        session.permanent = True

    @app.before_request
    def csrf_and_auth():
        if request.method not in ("GET", "HEAD", "OPTIONS"):
            if not core.csrf_valid(request.form.get("_csrf")):
                return error_page(419, "نشست این صفحه منقضی شده یا درخواست معتبر نیست. صفحه را دوباره باز کن و دوباره امتحان کن.")
        if request.endpoint in GUEST_ENDPOINTS or request.endpoint is None:
            return None
        if g.user is None:
            flash("برای ادامه ابتدا وارد حسابت شو.", "error")
            return redirect(url("login", next=request.full_path.rstrip("?")) if request.method == "GET" else url("login"), 303)

    @app.after_request
    def security_headers(resp):
        resp.headers.setdefault("Content-Security-Policy", CSP)
        resp.headers.setdefault("X-Content-Type-Options", "nosniff")
        resp.headers.setdefault("X-Frame-Options", "DENY")
        resp.headers.setdefault("Referrer-Policy", "no-referrer")
        resp.headers.setdefault("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
        if request.endpoint != "static":
            resp.headers.setdefault("Cache-Control", "no-store")
        return resp

    @app.errorhandler(AppError)
    def app_error(e):
        msg = " ".join(e.messages()) if isinstance(e, ValidationError) else (str(e) or "خطا در پردازش درخواست.")
        return error_page(e.status, msg)

    @app.errorhandler(404)
    def not_found(_):
        return error_page(404, "صفحه یا مورد درخواستی پیدا نشد.")

    @app.errorhandler(405)
    def not_allowed(_):
        return error_page(405, "این روش درخواست برای این آدرس مجاز نیست.")

    @app.errorhandler(413)
    def too_big(_):
        return error_page(413, "حجم فایل بیشتر از حد مجاز است.")

    @app.errorhandler(Exception)
    def crash(e):
        from werkzeug.exceptions import HTTPException
        if isinstance(e, HTTPException):
            return error_page(e.code or 500, e.description or "خطا")
        rid = secrets.token_hex(4)
        app.logger.exception("Unhandled exception [%s]", rid)
        return error_page(500, "خطای داخلی برنامه. دوباره امتحان کن؛ اگر ادامه داشت کد پیگیری زیر را بده.", rid)


def flash(message, category="ok"):
    session.setdefault("flashes", []).append([category, message])


def error_page(status, message, request_id=None):
    try:
        return make_response(render_template("pages/error.html", title="خطا", status=status, message=message,
                                             request_id=request_id, **page_ctx()), status)
    except Exception:
        return make_response(f"<!doctype html><meta charset='utf-8'><title>خطا</title><p>{message}</p>", status)


def page_ctx():
    return {"user": g.get("user"), "prefs": g.get("prefs", core.SETTING_DEFAULTS), "unread": g.get("unread", 0), "tz": g.get("prefs", {}).get("timezone", "")}


def render(page, status=200, **data):
    data.setdefault("active", "")
    data["flashes"] = session.pop("flashes", [])
    data.update(page_ctx())
    return make_response(render_template(f"pages/{page}.html", **data), status)


def back(fallback=""):
    return redirect(safe_next(request.form.get("next"), url(fallback)), 303)


def uid_():
    return g.user["id"]


def guard(ok_message, fn, fallback):
    try:
        fn()
        flash(ok_message)
    except (ValidationError, ConflictError) as e:
        flash(" ".join(e.messages()) if isinstance(e, ValidationError) else str(e), "error")
    return back(fallback)


def form_task():
    f = request.form
    return {"title": f.get("title", "")[:200], "description": f.get("description", "")[:2000],
            "category_id": f.get("category_id", ""), "project_id": f.get("project_id", ""),
            "priority": f.get("priority", ""), "status": f.get("status") or "todo", "start": f.get("start", ""),
            "due": f.get("due", ""), "start_time": f.get("start_time", ""), "duration": f.get("duration", ""),
            "progress": f.get("progress") or "0", "remind_before": f.get("remind_before", ""),
            "repeat_type": f.get("repeat_type") or "none", "repeat_every": f.get("repeat_every") or "1",
            "repeat_days": f.getlist("repeat_days") + f.getlist("repeat_days[]"), "repeat_until": f.get("repeat_until", "")}


def qint(name, default=0):
    try:
        return int(request.args.get(name, default))
    except (TypeError, ValueError):
        return default


# ============================================================================= routes
def register_routes(app):
    r = app.route

    @r("/healthz")
    def healthz():
        return "ok"

    # ---- guests ------------------------------------------------------------------
    @r("/login")
    def login():
        nxt = safe_next(request.args.get("next"), "/")
        if g.user:
            return redirect(nxt, 303)
        return render("login", title="ورود", errors=[], login="", next=nxt)

    @r("/login", methods=["POST"])
    def login_post():
        nxt = safe_next(request.form.get("next"), "/")
        login_ = (request.form.get("login") or "").strip()[:254]
        try:
            user = core.attempt_login(login_, request.form.get("password") or "")
        except AuthError as e:
            return render("login", e.status, title="ورود", errors=[str(e)], login=login_, next=nxt)
        _sign_in(user)
        flash("خوش آمدی" + ("، " + user["full_name"] if user["full_name"] else "") + "!")
        return redirect(nxt, 303)

    @r("/register")
    def register():
        if g.user:
            return redirect("/", 303)
        return render("register", title="ثبت‌نام", errors=[], v={"username": "", "email": "", "full_name": ""}, maxPw=core.MAX_PW_BYTES)

    @r("/register", methods=["POST"])
    def register_post():
        f = request.form
        v = {"username": f.get("username", "").strip()[:100], "email": f.get("email", "").strip().lower()[:300],
             "full_name": f.get("full_name", "").strip()[:60]}
        try:
            user, claimed = core.register({**v, "password": f.get("password", ""), "password2": f.get("password2", "")})
        except ValidationError as e:
            return render("register", 422, title="ثبت‌نام", errors=e.messages(), v=v, maxPw=core.MAX_PW_BYTES)
        except (ConflictError, AuthError) as e:
            return render("register", e.status, title="ثبت‌نام", errors=[str(e)], v=v, maxPw=core.MAX_PW_BYTES)
        _sign_in(user)
        flash("حساب ساخته شد. خوش آمدی!")
        if claimed:
            flash("کارها و پروژه‌های قبلی سایت به حساب تو منتقل شد.")
        return redirect("/", 303)

    @r("/logout", methods=["POST"])
    def logout():
        if g.user:
            core.log_activity(g.user["id"], "logout", "خروج از حساب")
        session.clear()
        flash("از حساب خارج شدی.")
        return redirect(url("login"), 303)

    # ---- dashboard / panel -----------------------------------------------------------
    @r("/")
    def dashboard():
        return render("dashboard", title="داشبورد", active="dashboard", d=dm.dashboard_build(uid_(), g.user))

    @r("/panel")
    def panel():
        show_all = "all" in request.args
        return render("panel", title="پنل کاربری", active="account", showAll=show_all, p=dm.overview_panel(uid_(), show_all))

    # ---- tasks -------------------------------------------------------------------------
    @r("/tasks")
    def tasks():
        st = request.args.get("status", "")[:12]
        st = st if (st == "open" or st in lib.STATUSES) else ""
        sort = request.args.get("sort", "")[:10]
        sort = sort if sort in dm.SORTS else "smart"
        pr = qint("priority")
        f = {"q": request.args.get("q", "")[:100], "category_id": qint("category"), "priority": pr if pr in lib.PRIORITIES else 0,
             "status": st, "project_id": qint("project"), "overdue": request.args.get("overdue", "") == "1"}
        res = dm.task_listing(uid_(), f, sort, qint("page", 1))
        return render("tasks", title="وظایف", active="tasks", res=res, f=f, sort=sort,
                      categories=dm.categories_list(uid_()), projects=dm.projects_all(uid_()))

    def task_form_page(values, task, errors=None, status=200):
        return render("task_form", status, title="ویرایش وظیفه" if task else "وظیفه‌ی جدید", active="tasks", v=values, task=task,
                      errors=errors or {}, categories=dm.categories_list(uid_()), projects=dm.projects_all(uid_()))

    @r("/tasks/new")
    def task_new():
        return task_form_page({"title": "", "description": "", "category_id": str(qint("category") or ""), "project_id": str(qint("project") or ""),
                               "priority": "3", "status": "todo", "start": "", "due": request.args.get("due", "")[:12], "start_time": "",
                               "duration": "", "progress": "0", "remind_before": core.all_settings(uid_())["default_remind"],
                               "repeat_type": "none", "repeat_every": "1", "repeat_days": [], "repeat_until": ""}, None)

    @r("/tasks", methods=["POST"])
    def task_store():
        full = request.form.get("full", "1") == "1"
        try:
            dm.task_create(uid_(), form_task())
        except ValidationError as e:
            if full:
                return task_form_page(form_task(), None, e.errors, 422)
            flash(" ".join(e.messages()), "error")
            return back()
        flash("وظیفه اضافه شد.")
        return redirect(url("tasks"), 303) if full else back()

    @r("/tasks/<int:tid>/edit")
    def task_edit(tid):
        t = dm.task_get(uid_(), tid)
        return task_form_page({
            "title": t["title"], "description": t["description"], "category_id": str(t["category_id"] or ""), "project_id": str(t["project_id"] or ""),
            "priority": str(t["priority"]), "status": t["status"], "start": lib.jdate(t["start_date"]), "due": lib.jdate(t["due_date"]),
            "start_time": t["start_time"] or "", "duration": str(t["duration_min"] or ""), "progress": str(t["progress"]),
            "remind_before": "" if t["remind_before"] is None else str(t["remind_before"]), "repeat_type": t["repeat_type"],
            "repeat_every": str(t["repeat_every"]), "repeat_days": [] if t["repeat_days"] == "" else t["repeat_days"].split(","),
            "repeat_until": lib.jdate(t["repeat_until"])}, t)

    @r("/tasks/<int:tid>", methods=["POST"])
    def task_update(tid):
        try:
            dm.task_edit(uid_(), tid, form_task())
        except ValidationError as e:
            return task_form_page(form_task(), dm.task_get(uid_(), tid), e.errors, 422)
        flash("تغییرات ذخیره شد.")
        return redirect(url("tasks"), 303)

    @r("/tasks/<int:tid>/status", methods=["POST"])
    def task_status(tid):
        try:
            dm.task_set_status(uid_(), tid, request.form.get("status", "")[:12])
        except ValidationError as e:
            flash(" ".join(e.messages()), "error")
        return back()

    @r("/tasks/<int:tid>/toggle", methods=["POST"])
    def task_toggle(tid):
        dm.task_toggle(uid_(), tid)
        return back()

    @r("/tasks/<int:tid>/today", methods=["POST"])
    def task_today(tid):
        try:
            dm.task_schedule_today(uid_(), tid)
            flash("کار به برنامه‌ی امروز اضافه شد.")
        except ValidationError as e:
            flash(" ".join(e.messages()), "error")
        return back()

    @r("/tasks/<int:tid>/move", methods=["POST"])
    def task_move(tid):
        try:
            dm.task_move(uid_(), tid, request.form.get("date", "")[:10])
        except ValidationError as e:
            return jsonify(ok=False, error=" ".join(e.messages())), 422
        return jsonify(ok=True)

    @r("/tasks/<int:tid>/delete", methods=["POST"])
    def task_delete(tid):
        dm.task_delete(uid_(), tid)
        flash("وظیفه حذف شد.")
        return back("tasks")

    # ---- projects ------------------------------------------------------------------------
    @r("/projects")
    def projects():
        return render("projects", title="پروژه‌ها", active="projects", projects=dm.projects_with_progress(uid_()))

    @r("/projects", methods=["POST"])
    def project_store():
        try:
            dm.project_create(uid_(), request.form.get("name", ""))
            flash("پروژه ساخته شد.")
        except ValidationError as e:
            flash(" ".join(e.messages()), "error")
        return redirect(url("projects"), 303)

    @r("/projects/<int:pid>")
    def project_show(pid):
        p = dm.project_get(uid_(), pid)
        return render("project", title=p["name"], active="projects", project=p, tasks=dm.tasks_for_project(uid_(), pid),
                      categories=dm.categories_list(uid_()))

    @r("/projects/<int:pid>/delete", methods=["POST"])
    def project_delete(pid):
        dm.project_delete(uid_(), pid)
        flash("پروژه حذف شد.")
        return redirect(url("projects"), 303)

    # ---- categories ----------------------------------------------------------------------
    def categories_page(edit_id, errors, v, status=200):
        return render("categories", status, title="دسته‌بندی‌ها", active="categories", categories=dm.categories_list(uid_()),
                      editId=edit_id, errors=errors, v=v)

    def form_category():
        f = request.form
        return {"name": f.get("name", "")[:40], "icon": f.get("icon", "")[:8], "color": f.get("color", "")[:7], "description": f.get("description", "")[:200]}

    @r("/categories")
    def categories():
        return categories_page(qint("edit"), [], {"name": "", "icon": "📌", "color": "#3b82f6", "description": ""})

    @r("/categories", methods=["POST"])
    def category_store():
        f = form_category()
        try:
            dm.category_create(uid_(), f)
            flash("دسته‌بندی ساخته شد.")
        except (ValidationError, ConflictError) as e:
            return categories_page(0, e.messages() if isinstance(e, ValidationError) else [str(e)], f, e.status)
        return redirect(url("categories"), 303)

    @r("/categories/<int:cid>", methods=["POST"])
    def category_update(cid):
        f = form_category()
        try:
            dm.category_update(uid_(), cid, f)
            flash("دسته‌بندی ذخیره شد.")
        except (ValidationError, ConflictError) as e:
            return categories_page(cid, e.messages() if isinstance(e, ValidationError) else [str(e)], f, e.status)
        return redirect(url("categories"), 303)

    @r("/categories/<int:cid>/delete", methods=["POST"])
    def category_delete(cid):
        dm.category_delete(uid_(), cid)
        flash("دسته‌بندی حذف شد. کارهای آن بدون دسته باقی ماندند.")
        return redirect(url("categories"), 303)

    @r("/categories/<int:cid>/move", methods=["POST"])
    def category_move(cid):
        dm.category_move(uid_(), cid, -1 if request.form.get("dir") == "up" else 1)
        return redirect(url("categories"), 303)

    # ---- calendar --------------------------------------------------------------------------
    @r("/calendar")
    def calendar():
        return render("calendar", title="تقویم", active="calendar",
                      c=dm.calendar_build(uid_(), request.args.get("view", "")[:6], request.args.get("date", "")[:10]))

    # ---- habits ----------------------------------------------------------------------------
    def form_habit():
        f = request.form
        return {"name": f.get("name", "")[:60], "icon": f.get("icon", "")[:8], "color": f.get("color", "")[:7],
                "goal_type": f.get("goal_type", "")[:6], "goal_count": f.get("goal_count", "")[:2],
                "days": f.getlist("days") + f.getlist("days[]"), "remind_time": f.get("remind_time", "")[:8]}

    def habits_page(edit_id, errors, values, status=200):
        period = 30 if qint("period", 7) == 30 else 7
        return render("habits", status, title="عادت‌ها", active="habits", habits=dm.habits_overview(uid_()),
                      report=dm.habits_report(uid_(), period), period=period, editId=edit_id, errors=errors, values=values,
                      today_iso=lib.today())

    @r("/habits")
    def habits():
        return habits_page(qint("edit"), [], None)

    @r("/habits", methods=["POST"])
    def habit_store():
        f = form_habit()
        try:
            dm.habit_create(uid_(), f)
        except ValidationError as e:
            return habits_page(0, e.messages(), f, 422)
        flash("عادت جدید ساخته شد.")
        return redirect(url("habits"), 303)

    @r("/habits/<int:hid>", methods=["POST"])
    def habit_update(hid):
        f = form_habit()
        try:
            dm.habit_update(uid_(), hid, f)
        except ValidationError as e:
            return habits_page(hid, e.messages(), f, 422)
        flash("عادت ذخیره شد.")
        return redirect(url("habits"), 303)

    @r("/habits/<int:hid>/delete", methods=["POST"])
    def habit_delete(hid):
        dm.habit_delete(uid_(), hid)
        flash("عادت حذف شد.")
        return redirect(url("habits"), 303)

    @r("/habits/<int:hid>/toggle", methods=["POST"])
    def habit_toggle(hid):
        try:
            dm.habit_toggle(uid_(), hid, request.form.get("date", "")[:10] or lib.today())
        except ValidationError as e:
            flash(" ".join(e.messages()), "error")
        return back("habits")

    # ---- notifications ------------------------------------------------------------------------
    @r("/notifications")
    def notifications():
        dm.reminders_scan(uid_())
        g.unread = dm.notes_unread_count(uid_())
        return render("notifications", title="یادآوری‌ها", active="notifications", items=dm.notes_recent(uid_()))

    @r("/notifications/poll")
    def notifications_poll():
        dm.reminders_scan(uid_())
        items = [{"id": n["id"], "kind": n["kind"], "title": n["title"], "body": n["body"], "url": f"/notifications/{n['id']}/open"}
                 for n in dm.notes_unread(uid_(), 8)]
        return jsonify(unread=dm.notes_unread_count(uid_()), items=items)

    @r("/notifications/<int:nid>/open", methods=["GET", "POST"])
    def notification_open(nid):
        link = dm.note_open(uid_(), nid)
        return redirect(url("notifications") if link is None else safe_next("/" + link.lstrip("/"), url("notifications")), 303)

    @r("/notifications/read-all", methods=["POST"])
    def notifications_read_all():
        dm.notes_mark_all_read(uid_())
        return redirect(url("notifications"), 303)

    @r("/notifications/clear", methods=["POST"])
    def notifications_clear():
        dm.notes_clear_read(uid_())
        flash("اعلان‌های خوانده‌شده پاک شد.")
        return redirect(url("notifications"), 303)

    # ---- analytics / finance / assistant ------------------------------------------------------------
    @r("/analytics")
    def analytics():
        return render("analytics", title="گزارش‌ها", active="analytics", r=dm.analytics_report(uid_()))

    @r("/finance")
    def finance():
        t = request.args.get("type", "")[:8]
        t = t if t in ("income", "expense") else ""
        return render("finance", title="مدیریت مالی", active="finance",
                      f=dm.fin_month(uid_(), dm.month_key(request.args.get("m", "")[:7]), t, qint("page", 1)), type=t)

    @r("/finance/transactions", methods=["POST"])
    def fin_tx_add():
        f = request.form
        return guard("تراکنش ثبت شد.", lambda: dm.fin_add_transaction(uid_(), {
            "type": f.get("type", "")[:8], "amount": f.get("amount", "")[:20], "date": f.get("date", "")[:12],
            "category_id": f.get("category_id", ""), "note": f.get("note", "")[:200]}), "finance")

    @r("/finance/transactions/<int:i>/delete", methods=["POST"])
    def fin_tx_del(i):
        return guard("تراکنش حذف شد.", lambda: dm.fin_delete_transaction(uid_(), i), "finance")

    @r("/finance/categories", methods=["POST"])
    def fin_cat_add():
        f = request.form
        return guard("دسته‌بندی اضافه شد.", lambda: dm.fin_add_category(uid_(), f.get("name", "")[:40], f.get("type", "")[:8], f.get("color", "")[:7]), "finance")

    @r("/finance/categories/<int:i>/delete", methods=["POST"])
    def fin_cat_del(i):
        return guard("دسته‌بندی حذف شد.", lambda: dm.fin_delete_category(uid_(), i), "finance")

    @r("/finance/budgets", methods=["POST"])
    def fin_budget_set():
        f = request.form
        try:
            cid = int(f.get("category_id", "0"))
        except ValueError:
            cid = 0
        return guard("بودجه ذخیره شد.", lambda: dm.fin_set_budget(uid_(), cid, f.get("month", "")[:7], f.get("amount", "")[:20]), "finance")

    @r("/finance/budgets/<int:i>/delete", methods=["POST"])
    def fin_budget_del(i):
        return guard("بودجه حذف شد.", lambda: dm.fin_delete_budget(uid_(), i), "finance")

    def assistant_page(answer, ai_error, status=200):
        return render("assistant", status, title="دستیار هوشمند", active="assistant", a=dm.assistant_analyze(uid_()),
                      aiConfigured=dm.ai_configured(), answer=answer, aiError=ai_error, question=request.form.get("question", "")[:500])

    @r("/assistant")
    def assistant():
        return assistant_page(None, None)

    @r("/assistant/ask", methods=["POST"])
    def assistant_ask():
        try:
            answer = dm.assistant_ask(uid_(), request.form.get("question", "")[:500])
        except ValidationError as e:
            return assistant_page(None, " ".join(e.messages()), 422)
        except AuthError as e:
            return assistant_page(None, str(e), e.status)
        return assistant_page(answer, None)

    @r("/assistant/apply", methods=["POST"])
    def assistant_apply():
        try:
            n = dm.assistant_apply(uid_(), request.form.getlist("apply") + request.form.getlist("apply[]"))
            flash(lib.fa(n) + " پیشنهاد اعمال شد." if n else "هیچ پیشنهادی انتخاب نشده بود.", "ok" if n else "error")
        except ValidationError as e:
            flash(" ".join(e.messages()), "error")
        return redirect(url("assistant"), 303)

    # ---- settings / profile -------------------------------------------------------------------------
    def settings_page(errors, status=200):
        current = g.prefs["timezone"] or "Asia/Tehran"
        zones = list(core.COMMON_ZONES)
        if current not in zones:
            zones.insert(0, current)
        return render("settings", status, title="تنظیمات", active="settings", prefs=g.prefs, zones=zones, currentZone=current, errors=errors)

    @r("/settings")
    def settings():
        return settings_page([])

    @r("/settings", methods=["POST"])
    def settings_save():
        try:
            core.save_settings(uid_(), request.form)
        except ValidationError as e:
            return settings_page(e.messages(), 422)
        core.log_activity(uid_(), "settings", "")
        flash("تنظیمات ذخیره شد.")
        return redirect(url("settings"), 303)

    @r("/settings/avatar", methods=["POST"])
    def avatar_upload():
        try:
            core.save_avatar(g.user, request.files.get("avatar"))
        except ValidationError as e:
            return settings_page(e.messages(), 422)
        core.log_activity(uid_(), "avatar", "")
        flash("تصویر پروفایل ذخیره شد.")
        return redirect(url("settings"), 303)

    @r("/settings/avatar/delete", methods=["POST"])
    def avatar_remove():
        core.remove_avatar(g.user)
        flash("تصویر پروفایل حذف شد.")
        return redirect(url("settings"), 303)

    @r("/avatar")
    def avatar():
        p = core.avatar_path(g.user)
        if p is None:
            abort(404)
        mime = {".jpg": "image/jpeg", ".png": "image/png", ".webp": "image/webp"}[p.suffix]
        resp = send_file(p, mimetype=mime)
        resp.headers["Cache-Control"] = "private, max-age=3600"
        return resp

    def profile_page(v, errors, status=200):
        u = g.user
        v = v or {"username": u["username"], "email": u["email"], "full_name": u["full_name"] or ""}
        return render("profile", status, title="پروفایل", active="account", v=v, maxPw=core.MAX_PW_BYTES,
                      errors={"profile": [], "password": [], "delete": [], **errors})

    @r("/profile")
    def profile():
        return profile_page(None, {})

    @r("/profile", methods=["POST"])
    def profile_update():
        f = request.form
        v = {"username": f.get("username", "").strip()[:100], "email": f.get("email", "").strip().lower()[:300], "full_name": f.get("full_name", "").strip()[:60]}
        try:
            core.update_profile(g.user, {**v, "current_password": f.get("current_password", "")})
        except ValidationError as e:
            return profile_page(v, {"profile": e.messages()}, 422)
        except ConflictError as e:
            return profile_page(v, {"profile": [str(e)]}, 409)
        flash("پروفایل ذخیره شد.")
        return redirect(url("profile"), 303)

    @r("/profile/password", methods=["POST"])
    def profile_password():
        f = request.form
        try:
            version = core.change_password(g.user, {"current_password": f.get("current_password", ""),
                                                    "new_password": f.get("new_password", ""), "new_password2": f.get("new_password2", "")})
        except ValidationError as e:
            return profile_page(None, {"password": e.messages()}, 422)
        csrf_keep = core.csrf_token()
        session.clear()                       # fresh cookie; other devices are signed out through auth_version
        session["uid"], session["av"], session["csrf"] = g.user["id"], version, csrf_keep
        flash("رمز عبور تغییر کرد. نشست‌های دیگر این حساب بسته شدند.")
        return redirect(url("profile"), 303)

    @r("/profile/delete", methods=["POST"])
    def profile_delete():
        f = request.form
        try:
            core.delete_account(g.user, f.get("current_password", ""), bool(f.get("confirm", "")))
        except ValidationError as e:
            return profile_page(None, {"delete": e.messages()}, 422)
        session.clear()
        flash("حساب و همه‌ی اطلاعات آن حذف شد.")
        return redirect(url("register"), 303)


def _sign_in(user):
    session.clear()
    session["uid"], session["av"] = user["id"], user["auth_version"]
    session["csrf"] = secrets.token_hex(16)


app = create_app() if os.environ.get("PLANNER_AUTOCREATE", "1") == "1" else None

if __name__ == "__main__":
    host = os.environ.get("HOST", "127.0.0.1")
    port = int(os.environ.get("PORT", "5000"))
    (app or create_app()).run(host=host, port=port, debug=os.environ.get("FLASK_DEBUG") == "1")
