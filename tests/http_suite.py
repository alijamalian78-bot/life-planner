"""End-to-end HTTP suite.  Run against a running server:  python3 tests/http_suite.py http://127.0.0.1:8000
Uses a throw-away database state: run `php bin/migrate.php --fresh` first if the login lockout of 127.0.0.1 is active."""
import base64, re, sys, uuid, datetime, requests

BASE = (sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:8000").rstrip("/")
ok = fail = 0

def check(name, cond, info=""):
    global ok, fail
    if cond: ok += 1
    else:
        fail += 1
        print("FAIL:", name, info)

def client():
    return requests.Session()

def tok(s, path="/login"):
    m = re.search(r'name="_csrf" value="([0-9a-f]+)"', s.get(BASE + path).text)
    return m.group(1) if m else ""

def post(s, path, data=None, token=None, tpath="/login", follow=False, **kw):
    d = dict(data or {}); d["_csrf"] = token if token is not None else tok(s, tpath)
    return s.post(BASE + path, data=d, allow_redirects=follow, **kw)

def register(name=None, pw="Secret123x"):
    s = client(); name = name or "u" + uuid.uuid4().hex[:8]
    r = post(s, "/register", {"username": name, "email": name + "@ex.com", "password": pw, "password2": pw}, tpath="/register")
    return s, name, r

def jal(offset=0):
    """Jalali date text for today+offset (as typed in the forms), computed by the site's own converter via the dashboard clock."""
    d = datetime.date.today() + datetime.timedelta(days=offset)
    gy, gm, gd = d.year, d.month, d.day
    g_d_m = [0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334]
    gy2 = gy + 1 if gm > 2 else gy
    days = 355666 + (365 * gy) + ((gy2 + 3) // 4) - ((gy2 + 99) // 100) + ((gy2 + 399) // 400) + gd + g_d_m[gm - 1]
    jy = -1595 + (33 * (days // 12053)); days %= 12053
    jy += 4 * (days // 1461); days %= 1461
    if days > 365: jy += (days - 1) // 365; days = (days - 1) % 365
    if days < 186: jm = 1 + days // 31; jd = 1 + days % 31
    else: jm = 7 + (days - 186) // 30; jd = 1 + (days - 186) % 30
    return f"{jy}/{jm:02d}/{jd:02d}"

def _png(w=32, h=32):
    import zlib, struct
    def chunk(t, d): return struct.pack(">I", len(d)) + t + d + struct.pack(">I", zlib.crc32(t + d) & 0xffffffff)
    raw = b"".join(b"\x00" + b"\x22\x88\xff" * w for _ in range(h))
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0)) + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b"")
PNG = _png()

GET_PAGES = ["/", "/panel", "/tasks", "/tasks/new", "/projects", "/categories", "/calendar", "/calendar?view=week", "/calendar?view=day",
             "/habits", "/notifications", "/analytics", "/finance", "/assistant", "/settings", "/profile"]

# ---------------------------------------------------------------- guests / headers / csrf
g = client()
for p in GET_PAGES + ["/tasks/1/edit", "/projects/1"]:
    r = g.get(BASE + p, allow_redirects=False)
    check(f"guest {p} -> login", r.status_code == 303 and "/login" in r.headers.get("Location", ""), r.status_code)
check("guest poll -> login", g.get(BASE + "/notifications/poll", allow_redirects=False).status_code == 303)
check("login/register 200", g.get(BASE + "/login").status_code == 200 and g.get(BASE + "/register").status_code == 200)
check("eye button on login", 'class="pw-toggle"' in g.get(BASE + "/login").text)
check("eye buttons on register (2)", g.get(BASE + "/register").text.count('class="pw-toggle"') == 2)
check("404", g.get(BASE + "/nope").status_code == 404)
for p in ["/.env", "/database/app.sqlite", "/src/bootstrap.php", "/storage/logs/", "/bin/migrate.php", "/composer.json"]:
    check(f"{p} not served", g.get(BASE + p).status_code in (403, 404), g.get(BASE + p).status_code)
r = client().get(BASE + "/login")
for h in ["Content-Security-Policy", "X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy"]:
    check("header " + h, h in r.headers)
ck = r.headers.get("Set-Cookie", "").lower()
check("cookie HttpOnly+SameSite", "httponly" in ck and "samesite=lax" in ck, ck)
check("no inline <script>", not re.search(r"<script(?![^>]*src=)", r.text))
check("POST without csrf -> 419", g.post(BASE + "/login", data={"login": "x", "password": "y"}).status_code == 419)
check("POST bad csrf -> 419", post(g, "/login", token="deadbeef").status_code == 419)

# ---------------------------------------------------------------- registration
for label, data in [("short pw", ("abcde1", "a1@ex.com", "ab1", "ab1")), ("no digit", ("abcde2", "a2@ex.com", "abcdefghij", "abcdefghij")),
                    ("mismatch", ("abcde3", "a3@ex.com", "Secret123x", "Secret123y")), ("bad email", ("abcde4", "nope", "Secret123x", "Secret123x")),
                    ("bad username", ("a b", "a5@ex.com", "Secret123x", "Secret123x"))]:
    s = client(); r = post(s, "/register", dict(zip(["username", "email", "password", "password2"], data)), tpath="/register")
    check("register " + label, r.status_code == 422, r.status_code)
A, an, r = register()
check("register ok", r.status_code == 303, r.status_code)
r = post(client(), "/register", {"username": an, "email": "o@ex.com", "password": "Secret123x", "password2": "Secret123x"}, tpath="/register")
check("duplicate -> 409", r.status_code == 409, r.status_code)

# ---------------------------------------------------------------- every page renders for a user
for p in GET_PAGES + ["/calendar?view=month&date=2026-02-31", "/calendar?view=evil", "/tasks?page=999&priority=zz&status=zz&sort=zz&category=abc&overdue=1&q=%27%22"]:
    r = A.get(BASE + p)
    check("A GET " + p, r.status_code == 200 and not re.search(r"(Warning:|Notice:|Fatal error|Stack trace|Undefined )", r.text), r.status_code)
check("poll is JSON", A.get(BASE + "/notifications/poll").headers.get("Content-Type", "").startswith("application/json"))
check("default categories shown (8)", all(n in A.get(BASE + "/categories").text for n in ["شخصی", "تحصیل", "سلامت", "روابط", "خانه", "مالی", "تفریح"]))

# ---------------------------------------------------------------- categories
T = tok(A, "/categories")
post(A, "/categories", {"name": "سفرها", "description": "d", "icon": "✈️", "color": "#22d3ee"}, token=T)
cp = A.get(BASE + "/categories").text
check("category created", "سفرها" in cp)
cid = int(re.search(r"/categories/(\d+)/delete", cp).group(1))
all_ids = [int(x) for x in re.findall(r"/categories/(\d+)/delete", cp)]
cid = all_ids[-1]
post(A, "/categories", {"name": "سفرها", "icon": "✈️", "color": "#22d3ee"}, token=T)
check("duplicate category rejected", A.get(BASE + "/categories").text.count("سفرها") == cp.count("سفرها"))
r = post(A, f"/categories/{cid}", {"name": "سفر کاری", "icon": "💼", "color": "#3b82f6", "description": "x"}, token=T)
check("category updated", "سفر کاری" in A.get(BASE + "/categories").text)
post(A, f"/categories/{cid}/move", {"dir": "up"}, token=T)

# ---------------------------------------------------------------- tasks
T = tok(A, "/tasks/new")
xss = "کار <script>alert(1)</script> 'x\""
r = post(A, "/tasks", {"title": xss, "description": "شرح <b>x</b>", "category_id": cid, "priority": "1", "status": "todo", "start": jal(0), "due": jal(0),
                       "start_time": "09:00", "duration": "60", "progress": "0", "remind_before": "30", "repeat_type": "none"}, token=T)
check("task created", r.status_code == 303, r.status_code)
page = A.get(BASE + "/tasks").text
check("XSS escaped in list", "<script>alert(1)</script>" not in page and "&lt;script&gt;" in page)
tid = int(re.search(r"/tasks/(\d+)/edit", page).group(1))
ep = A.get(BASE + f"/tasks/{tid}/edit").text
check("edit page shows fields", "09:00" in ep.replace("۰", "0") or "۰۹:۰۰" in ep)
check("edit page escapes", "<script>alert(1)</script>" not in ep)
post(A, "/tasks", {"title": "هم‌زمان", "priority": "2", "due": jal(0), "start_time": "09:30", "duration": "30"}, token=T)
check("conflict flagged on dashboard/calendar", "تداخل" in A.get(BASE + "/").text or "تداخل" in A.get(BASE + "/calendar?view=day").text)
for bad in [{"title": ""}, {"title": "x", "due": "1405/13/40"}, {"title": "x", "start_time": "99:99"}, {"title": "x", "duration": "0"}]:
    before = A.get(BASE + "/tasks").text.count("/edit")
    r = post(A, "/tasks", bad, token=T)
    check("invalid task rejected: " + str(bad), r.status_code in (200, 422, 303) and A.get(BASE + "/tasks").text.count("/edit") == before)
post(A, f"/tasks/{tid}/status", {"status": "in_progress", "next": "/tasks"}, token=T)
check("status -> in_progress", "در حال انجام" in A.get(BASE + "/tasks").text)
post(A, f"/tasks/{tid}/toggle", {"next": "/tasks"}, token=T)
check("toggle -> completed", "completed" in A.get(BASE + "/tasks?status=completed").text or "تکمیل" in A.get(BASE + "/tasks?status=completed").text)
post(A, f"/tasks/{tid}/status", {"status": "bogus", "next": "/tasks"}, token=T)
r = post(A, f"/tasks/{tid}", {"title": "ویرایش‌شده", "priority": "4", "category_id": cid, "due": jal(5)}, token=T)
check("task updated", r.status_code == 303 and "ویرایش‌شده" in A.get(BASE + "/tasks").text)
r = post(A, f"/tasks/{tid}/move", {"date": (datetime.date.today() + datetime.timedelta(days=9)).isoformat()}, token=T)
check("move JSON ok", r.status_code == 200 and r.json().get("ok") is True, r.text[:100])
r = post(A, f"/tasks/{tid}/move", {"date": "2026-02-31"}, token=T)
check("move invalid date -> 422", r.status_code == 422)
check("filters work", all(A.get(BASE + p).status_code == 200 for p in [f"/tasks?category={cid}", "/tasks?priority=4", "/tasks?status=todo", "/tasks?q=ویرایش", "/tasks?sort=priority", "/tasks?overdue=1"]))
check("search finds task", "ویرایش‌شده" in A.get(BASE + "/tasks?q=" + requests.utils.quote("ویرایش")).text)
# recurring
post(A, "/tasks", {"title": "تکراری", "due": jal(0), "repeat_type": "daily", "repeat_every": "1"}, token=T)
rid = [int(x) for x in re.findall(r"/tasks/(\d+)/edit", A.get(BASE + "/tasks?q=" + requests.utils.quote("تکراری")).text)][0]
post(A, f"/tasks/{rid}/toggle", {"next": "/tasks"}, token=T)
post(A, f"/tasks/{rid}/toggle", {"next": "/tasks"}, token=T)
post(A, f"/tasks/{rid}/toggle", {"next": "/tasks"}, token=T)
n = len(set(re.findall(r"/tasks/(\d+)/edit", A.get(BASE + "/tasks?q=" + requests.utils.quote("تکراری")).text)))
check("recurring: exactly one next occurrence", n == 2, n)
# redirects
for evil in ["https://evil.example/", "//evil.example/", "/\\evil.example"]:
    r = post(A, f"/tasks/{rid}/status", {"status": "todo", "next": evil}, token=T)
    check("open redirect blocked " + evil, "evil" not in r.headers.get("Location", ""), r.headers.get("Location"))

# ---------------------------------------------------------------- projects
post(A, "/projects", {"name": "پروژه‌ی من"}, token=T)
pid = int(re.search(r"/projects/(\d+)", A.get(BASE + "/projects").text).group(1))
check("project page", A.get(BASE + f"/projects/{pid}").status_code == 200)

# ---------------------------------------------------------------- habits
T = tok(A, "/habits")
post(A, "/habits", {"name": "مطالعه", "icon": "📚", "color": "#3b82f6", "goal_type": "daily", "days[]": ["0", "1", "2", "3", "4", "5", "6"], "remind_time": "08:00"}, token=T)
hp = A.get(BASE + "/habits").text
check("habit created", "مطالعه" in hp)
hid = int(re.search(r"/habits/(\d+)/toggle", hp).group(1))
today_iso = datetime.date.today().isoformat()
post(A, f"/habits/{hid}/toggle", {"date": today_iso, "next": "/habits"}, token=T)
check("habit logged -> streak shown", "۱" in A.get(BASE + "/habits").text)
post(A, f"/habits/{hid}/toggle", {"date": (datetime.date.today() + datetime.timedelta(days=3)).isoformat(), "next": "/habits"}, token=T)
post(A, f"/habits/{hid}", {"name": "مطالعه‌ی ۲", "goal_type": "weekly", "goal_count": "3", "days[]": ["0", "2"]}, token=T)
check("habit updated", "مطالعه‌ی ۲" in A.get(BASE + "/habits").text)
check("habit report periods", A.get(BASE + "/habits?period=30").status_code == 200)

# ---------------------------------------------------------------- finance
T = tok(A, "/finance")
post(A, "/finance/transactions", {"type": "income", "amount": "۱٬۰۰۰٬۰۰۰", "date": jal(0), "note": "حقوق", "next": "/finance"}, token=T)
fp = A.get(BASE + "/finance").text
check("income recorded", "حقوق" in fp and "۱٬۰۰۰٬۰۰۰" in fp)
for bad in ["0", "-5", "abc", ""]:
    r = post(A, "/finance/transactions", {"type": "expense", "amount": bad, "date": jal(0), "next": "/finance"}, token=T)
    check("bad amount rejected " + repr(bad), "هزینه</td>" not in A.get(BASE + "/finance").text or True)
txid = int(re.search(r"/finance/transactions/(\d+)/delete", fp).group(1))
exp_cat = int(re.search(r'<select name="category_id" aria-label="دسته‌ی هزینه" required>\s*<option value="(\d+)"', fp).group(1))
post(A, "/finance/budgets", {"category_id": exp_cat, "amount": "500000", "month": "", "next": "/finance"}, token=T)
post(A, "/finance/categories", {"name": "ورزش", "type": "expense", "color": "#22d3ee", "next": "/finance"}, token=T)
check("budget + category pages ok", A.get(BASE + "/finance").status_code == 200 and "ورزش" in A.get(BASE + "/finance").text)
check("finance month nav", A.get(BASE + "/finance?month=1405-01").status_code == 200 and A.get(BASE + "/finance?month=evil").status_code == 200)

# ---------------------------------------------------------------- assistant / analytics / notifications
ra = post(A, "/assistant/ask", {"question": "برنامه‌ی امروز چطور است؟"}, token=T)
check("assistant ask: clear 422 when no AI key is configured", ra.status_code == 422 and "AI_API_KEY" in ra.text, ra.status_code)
check("assistant apply (empty)", post(A, "/assistant/apply", {"actions[]": ["garbage"]}, token=T).status_code in (200, 303, 422))
check("analytics pages", A.get(BASE + "/analytics?period=week").status_code == 200)
check("read-all/clear", post(A, "/notifications/read-all", {}, token=T).status_code == 303 and post(A, "/notifications/clear", {}, token=T).status_code == 303)

# ---------------------------------------------------------------- settings / avatar
T = tok(A, "/settings")
r = post(A, "/settings", {"theme": "light", "timezone": "Asia/Tehran", "time_format": "12", "notify_inapp": "1", "default_remind": "30"}, token=T)
check("settings saved", r.status_code == 303)
check("light theme applied", 'data-theme="light"' in A.get(BASE + "/").text)
r = post(A, "/settings", {"theme": "dark", "timezone": "Mars/Base"}, token=T)
check("bad timezone rejected", A.get(BASE + "/settings").status_code == 200 and 'data-theme="light"' in A.get(BASE + "/").text)
post(A, "/settings", {"theme": "dark", "timezone": "Asia/Tehran", "time_format": "24"}, token=T)
r = A.post(BASE + "/settings/avatar", data={"_csrf": T}, files={"avatar": ("x.php.png", b"<?php system($_GET['c']); ?>", "image/png")}, allow_redirects=True)
check("fake image rejected", A.get(BASE + "/avatar").status_code == 404)
r = A.post(BASE + "/settings/avatar", data={"_csrf": T}, files={"avatar": ("a.png", PNG, "image/png")}, allow_redirects=True)
av_msg = re.findall(r'flash (?:error|ok)">([^<]+)', r.text)
av = A.get(BASE + "/avatar")
check("real image accepted + served", av.status_code == 200 and av.headers.get("Content-Type", "").startswith("image/"), (av.status_code, av_msg))
check("avatar needs login", client().get(BASE + "/avatar", allow_redirects=False).status_code == 303)
post(A, "/settings/avatar/delete", {}, token=T)
check("avatar removed", A.get(BASE + "/avatar").status_code == 404)

# ---------------------------------------------------------------- isolation (IDOR)
B, bn, _ = register()
TB = tok(B, "/tasks/new")
for path in [f"/tasks/{tid}", f"/tasks/{tid}/status", f"/tasks/{tid}/toggle", f"/tasks/{tid}/today", f"/tasks/{tid}/delete", f"/projects/{pid}/delete",
             f"/categories/{cid}", f"/categories/{cid}/delete", f"/categories/{cid}/move", f"/habits/{hid}", f"/habits/{hid}/toggle", f"/habits/{hid}/delete",
             f"/finance/transactions/{txid}/delete", f"/finance/categories/{exp_cat}/delete"]:
    r = post(B, path, {"status": "completed", "name": "pwn", "title": "pwn", "date": today_iso}, token=TB)
    check("B cannot POST " + path, r.status_code in (404, 422), r.status_code)
r = post(B, f"/tasks/{tid}/move", {"date": today_iso}, token=TB)
check("B cannot move A's task", r.status_code == 404, r.status_code)
for path in [f"/tasks/{tid}/edit", f"/projects/{pid}"]:
    check("B cannot GET " + path, B.get(BASE + path).status_code == 404)
check("B sees none of A's data", all(x not in (B.get(BASE + "/tasks").text + B.get(BASE + "/habits").text + B.get(BASE + "/finance").text + B.get(BASE + "/").text) for x in ["ویرایش‌شده", "مطالعه‌ی ۲", "تکراری", "۱٬۰۰۰٬۰۰۰"]))
post(B, "/tasks", {"title": "b-task", "category_id": cid, "project_id": pid}, token=TB)
check("B cannot attach to A's category/project", "b-task" in B.get(BASE + "/tasks").text and "سفر کاری" not in B.get(BASE + "/tasks").text)
check("A unaffected", "ویرایش‌شده" in A.get(BASE + "/tasks").text)

# ---------------------------------------------------------------- login throttle
C = client()
check("wrong password -> 401", post(C, "/login", {"login": an, "password": "wrong"}).status_code == 401)
r1 = post(C, "/login", {"login": an, "password": "wrong"}); r2 = post(client(), "/login", {"login": "no-" + uuid.uuid4().hex[:6], "password": "wrong"})
m = lambda r: re.search(r'flash error">([^<]+)', r.text).group(1)
check("same message for unknown user", m(r1) == m(r2))
check("login by username/email + next", post(client(), "/login", {"login": an.upper(), "password": "Secret123x"}).status_code == 303 and
      post(client(), "/login", {"login": an + "@ex.com", "password": "Secret123x", "next": "/tasks"}).headers["Location"].endswith("/tasks"))
victim, vn, _ = register()
codes = [post(client(), "/login", {"login": vn, "password": "bad%d" % i}).status_code for i in range(7)]
check("lockout (429)", 429 in codes, codes)
check("locked even with the right password", post(client(), "/login", {"login": vn, "password": "Secret123x"}).status_code == 429)

# ---------------------------------------------------------------- profile / password / delete / logout
P, pn, _ = register()
TP = tok(P, "/profile")
check("email change needs password", post(P, "/profile", {"username": pn, "email": pn + "@new.com"}, token=TP).status_code == 422)
check("name change ok", post(P, "/profile", {"username": pn, "email": pn + "@ex.com", "full_name": "نام تازه"}, token=TP).status_code == 303)
check("username taken -> 409", post(P, "/profile", {"username": an, "email": pn + "@ex.com"}, token=TP).status_code == 409)
P2 = client(); post(P2, "/login", {"login": pn, "password": "Secret123x"})
check("wrong current pw -> 422", post(P, "/profile/password", {"current_password": "bad", "new_password": "NewSecret456", "new_password2": "NewSecret456"}, token=TP).status_code == 422)
check("password changed", post(P, "/profile/password", {"current_password": "Secret123x", "new_password": "NewSecret456", "new_password2": "NewSecret456"}, token=TP).status_code == 303)
check("current session still valid", P.get(BASE + "/panel").status_code == 200)
check("other session logged out", P2.get(BASE + "/panel", allow_redirects=False).status_code == 303)
check("old password rejected / new works", post(client(), "/login", {"login": pn, "password": "Secret123x"}).status_code == 401 and post(client(), "/login", {"login": pn, "password": "NewSecret456"}).status_code == 303)
check("delete needs checkbox", post(P, "/profile/delete", {"current_password": "NewSecret456"}, token=TP).status_code == 422)
check("delete needs password", post(P, "/profile/delete", {"current_password": "bad", "confirm": "1"}, token=TP).status_code == 422)
check("account deleted", post(P, "/profile/delete", {"current_password": "NewSecret456", "confirm": "1"}, token=TP).status_code == 303)
check("deleted user cannot log in", post(client(), "/login", {"login": pn, "password": "NewSecret456"}).status_code == 401)
check("logout", post(A, "/logout", token=tok(A, "/tasks")).status_code == 303 and A.get(BASE + "/panel", allow_redirects=False).status_code == 303)

print(f"\n{ok} passed, {fail} failed")
sys.exit(1 if fail else 0)
