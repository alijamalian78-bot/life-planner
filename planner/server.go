package planner

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

//go:embed all:templates static
var assetFS embed.FS

const csp = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; " +
	"font-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"

const sessionCookie = "pl_session"
const sessionTTL = 8 * time.Hour
const maxBody = 3 << 20

// App holds everything shared between requests.
type App struct {
	DB     *sql.DB
	Secret []byte
	pages  map[string]*template.Template
	mux    *http.ServeMux
	assets map[string]string // static path -> version
}

// ---------------------------------------------------------------- construction

func secretKey() []byte {
	if env := os.Getenv("SECRET_KEY"); env != "" {
		return []byte(env)
	}
	f := filepath.Join(DataDir(), "secret.key")
	if b, err := os.ReadFile(f); err == nil && len(bytes.TrimSpace(b)) > 0 {
		return bytes.TrimSpace(b)
	}
	buf := make([]byte, 32)
	_, _ = rand.Read(buf)
	key := []byte(hex.EncodeToString(buf))
	_ = os.WriteFile(f, key, 0o600)
	return key
}

// NewApp opens the database at dbPath (":memory:" ok) and builds the router.
func NewApp(dbPath string) (*App, error) {
	db, _, err := OpenDB(dbPath)
	if err != nil {
		return nil, err
	}
	a := &App{DB: db, Secret: secretKey(), mux: http.NewServeMux(), assets: map[string]string{}}
	if err := a.loadTemplates(); err != nil {
		return nil, err
	}
	a.computeAssetVersions()
	a.routes()
	return a, nil
}

func (a *App) computeAssetVersions() {
	_ = fs.WalkDir(assetFS, "static", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		b, err := assetFS.ReadFile(p)
		if err == nil {
			sum := sha256.Sum256(b)
			a.assets[strings.TrimPrefix(p, "static/")] = hex.EncodeToString(sum[:4])
		}
		return nil
	})
}

func (a *App) loadTemplates() error {
	a.pages = map[string]*template.Template{}
	entries, err := fs.ReadDir(assetFS, "templates/pages")
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".html") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".html")
		t, err := template.New(name).Option("missingkey=error").Funcs(a.funcMap()).ParseFS(assetFS, "templates/base.html", "templates/_macros.html", "templates/pages/"+e.Name())
		if err != nil {
			return fmt.Errorf("template %s: %w", name, err)
		}
		a.pages[name] = t
	}
	return nil
}

// Handler is the root http.Handler.
func (a *App) Handler() http.Handler { return a.mux }

// ---------------------------------------------------------------- sessions (signed cookie)

type Session struct {
	UID     int         `json:"uid,omitempty"`
	AV      int         `json:"av,omitempty"`
	CSRF    string      `json:"csrf,omitempty"`
	Flashes [][2]string `json:"fl,omitempty"`
	Exp     int64       `json:"exp"`
}

func (a *App) sign(payload string) string {
	m := hmac.New(sha256.New, a.Secret)
	m.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (a *App) readSession(r *http.Request) *Session {
	s := &Session{}
	ck, err := r.Cookie(sessionCookie)
	if err != nil {
		return s
	}
	i := strings.LastIndexByte(ck.Value, '.')
	if i < 0 {
		return s
	}
	payload, sig := ck.Value[:i], ck.Value[i+1:]
	if subtle.ConstantTimeCompare([]byte(sig), []byte(a.sign(payload))) != 1 {
		return s
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return s
	}
	var got Session
	if json.Unmarshal(raw, &got) != nil || got.Exp < time.Now().Unix() {
		return s
	}
	return &got
}

func (a *App) writeSession(w http.ResponseWriter, s *Session, secure bool) {
	s.Exp = time.Now().Add(sessionTTL).Unix()
	raw, _ := json.Marshal(s)
	payload := base64.RawURLEncoding.EncodeToString(raw)
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: payload + "." + a.sign(payload), Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: secure, MaxAge: int(sessionTTL.Seconds())})
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ---------------------------------------------------------------- request context

// Ctx is everything a handler needs for one request.
type Ctx struct {
	App    *App
	W      http.ResponseWriter
	R      *http.Request
	S      *Store
	User   Row               // nil for guests
	Prefs  map[string]string // user settings with defaults
	Unread int
	Sess   *Session

	committed bool
}

type HandlerFunc func(c *Ctx)

// UID is the signed-in user's id (0 for guests).
func (c *Ctx) UID() int {
	if c.User == nil {
		return 0
	}
	return c.User.I("id")
}

// CSRF returns the session's CSRF token, creating it on first use.
func (c *Ctx) CSRF() string {
	if c.Sess.CSRF == "" {
		c.Sess.CSRF = randHex(16)
	}
	return c.Sess.CSRF
}

// Flash queues a message for the next page. Category: "ok" (default) or "error".
func (c *Ctx) Flash(msg string, cat ...string) {
	k := "ok"
	if len(cat) > 0 {
		k = cat[0]
	}
	c.Sess.Flashes = append(c.Sess.Flashes, [2]string{k, msg})
}

// SignIn stores the user in the session.
func (c *Ctx) SignIn(user Row) {
	keep := c.CSRF()
	*c.Sess = Session{UID: user.I("id"), AV: user.I("auth_version"), CSRF: keep}
}

// SignOut clears the session but keeps the CSRF token (the next page is a form).
func (c *Ctx) SignOut() {
	keep := c.CSRF()
	*c.Sess = Session{CSRF: keep}
}

// Arg reads a query-string parameter.
func (c *Ctx) Arg(name string) string { return c.R.URL.Query().Get(name) }

// HasArg reports whether the query string contains the parameter.
func (c *Ctx) HasArg(name string) bool { _, ok := c.R.URL.Query()[name]; return ok }

// QInt reads an integer query parameter with a default.
func (c *Ctx) QInt(name string, def ...int) int {
	d := 0
	if len(def) > 0 {
		d = def[0]
	}
	n, err := strconv.Atoi(c.R.URL.Query().Get(name))
	if err != nil {
		return d
	}
	return n
}

// Form returns the parsed POST form (urlencoded or multipart).
func (c *Ctx) Form() url.Values {
	if c.R.PostForm == nil {
		_ = c.R.ParseMultipartForm(maxBody)
	}
	return c.R.PostForm
}

// FormGet is Form().Get(name).
func (c *Ctx) FormGet(name string) string { return c.Form().Get(name) }

// FormList returns name and name[] values together (the old HTTP suite posts days[]).
func (c *Ctx) FormList(name string) []string {
	f := c.Form()
	return append(append([]string{}, f[name]...), f[name+"[]"]...)
}

// PathInt reads a {name} path segment as an int (404 when it is not a number).
func (c *Ctx) PathInt(name string) int {
	n, err := strconv.Atoi(c.R.PathValue(name))
	if err != nil {
		panic(&NotFound{})
	}
	return n
}

// URI is the current path with its query string.
func (c *Ctx) URI() string {
	u := c.R.URL.RequestURI()
	return strings.TrimSuffix(u, "?")
}

// SafeNext only allows local paths.
func SafeNext(target, fallback string) string {
	t := strings.TrimSpace(target)
	if strings.HasPrefix(t, "/") && !strings.HasPrefix(t, "//") && !strings.ContainsAny(t, "\\\n\r") {
		return t
	}
	return fallback
}

// URL builds "/path?k=v" skipping empty values: URL("tasks", "page", 2, "q", "").
func URL(path string, kv ...any) string {
	p := "/" + strings.TrimLeft(path, "/")
	q := url.Values{}
	var order []string
	for i := 0; i+1 < len(kv); i += 2 {
		k, v := toStr(kv[i]), toStr(kv[i+1])
		if v == "" {
			continue
		}
		if _, ok := q[k]; !ok {
			order = append(order, k)
		}
		q.Add(k, v)
	}
	if len(order) == 0 {
		return p
	}
	var parts []string
	for _, k := range order {
		for _, v := range q[k] {
			parts = append(parts, url.QueryEscape(k)+"="+url.QueryEscape(v))
		}
	}
	return p + "?" + strings.Join(parts, "&")
}

// Redirect sends a 303.
func (c *Ctx) Redirect(to string) {
	c.finishSession()
	http.Redirect(c.W, c.R, to, http.StatusSeeOther)
	c.committed = true
}

// Back redirects to the form's hidden "next" field, else to fallback (a path like "tasks").
func (c *Ctx) Back(fallback string) {
	c.Redirect(SafeNext(c.FormGet("next"), URL(fallback)))
}

// Guard runs fn; on success flashes okMessage, on validation/conflict errors flashes the error. Then goes back.
func (c *Ctx) Guard(okMessage string, fn func() error, fallback string) {
	if err := fn(); err != nil {
		switch err.(type) {
		case *ValidationError, *ConflictError:
			c.Flash(strings.Join(ErrorMessages(err), " "), "error")
		default:
			panic(err)
		}
	} else if okMessage != "" {
		c.Flash(okMessage)
	}
	c.Back(fallback)
}

func (c *Ctx) finishSession() {
	if c.committed {
		return
	}
	c.App.writeSession(c.W, c.Sess, c.R.TLS != nil)
}

// JSON writes a JSON response.
func (c *Ctx) JSON(status int, v any) {
	c.finishSession()
	c.W.Header().Set("Content-Type", "application/json; charset=utf-8")
	c.W.WriteHeader(status)
	_ = json.NewEncoder(c.W).Encode(v)
	c.committed = true
}

// Text writes a plain text response.
func (c *Ctx) Text(status int, s string) {
	c.finishSession()
	c.W.Header().Set("Content-Type", "text/plain; charset=utf-8")
	c.W.WriteHeader(status)
	_, _ = c.W.Write([]byte(s))
	c.committed = true
}

func (c *Ctx) accent() (string, string) {
	ck, err := c.R.Cookie("pl_accent")
	if err != nil || !ValidColor(ck.Value) {
		return "", ""
	}
	v := ck.Value
	r, _ := strconv.ParseInt(v[1:3], 16, 32)
	g, _ := strconv.ParseInt(v[3:5], 16, 32)
	b, _ := strconv.ParseInt(v[5:7], 16, 32)
	on := "#ffffff"
	if 0.299*float64(r)+0.587*float64(g)+0.114*float64(b) > 150 {
		on = "#06101f"
	}
	return v, on
}

// Render shows templates/pages/<page>.html with status 200.
func (c *Ctx) Render(page string, data map[string]any) { c.RenderStatus(200, page, data) }

// RenderStatus renders with the common template data merged in:
// user, prefs, unread, flashes, csrf, uri, today, accent, on_accent, active, title.
func (c *Ctx) RenderStatus(status int, page string, data map[string]any) {
	if data == nil {
		data = map[string]any{}
	}
	if _, ok := data["active"]; !ok {
		data["active"] = ""
	}
	if _, ok := data["title"]; !ok {
		data["title"] = ""
	}
	prefs := c.Prefs
	if prefs == nil {
		prefs = map[string]string{}
		for k, v := range SettingDefaults {
			prefs[k] = v
		}
	}
	var user any
	if c.User != nil {
		user = c.User
	}
	data["user"] = user
	data["prefs"] = prefs
	data["unread"] = c.Unread
	data["flashes"] = c.Sess.Flashes
	c.Sess.Flashes = nil
	data["csrf"] = c.CSRF()
	data["uri"] = c.URI()
	data["today"] = c.S.Today()
	data["tz"] = prefs["timezone"]
	data["accent"], data["on_accent"] = c.accent()

	t := c.App.pages[page]
	if t == nil {
		panic(fmt.Errorf("unknown page %q", page))
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "base", data); err != nil {
		panic(fmt.Errorf("render %s: %w", page, err))
	}
	c.finishSession()
	c.W.Header().Set("Content-Type", "text/html; charset=utf-8")
	c.W.WriteHeader(status)
	_, _ = c.W.Write(buf.Bytes())
	c.committed = true
}

// ErrorPage renders pages/error.html (falls back to bare HTML if that fails).
func (c *Ctx) ErrorPage(status int, message string, requestID ...string) {
	rid := ""
	if len(requestID) > 0 {
		rid = requestID[0]
	}
	defer func() {
		if r := recover(); r != nil && !c.committed {
			c.W.Header().Set("Content-Type", "text/html; charset=utf-8")
			c.W.WriteHeader(status)
			fmt.Fprintf(c.W, "<!doctype html><meta charset='utf-8'><title>خطا</title><p>%s</p>", template.HTMLEscapeString(message))
			c.committed = true
		}
	}()
	c.RenderStatus(status, "error", map[string]any{"title": "خطا", "status": status, "message": message, "request_id": rid})
}

// ---------------------------------------------------------------- routing

type routeOpt struct{ guest bool }

// Guest marks a route as reachable without signing in.
var Guest = routeOpt{guest: true}

// handle registers "METHOD /path/{id}" with the full request pipeline.
func (a *App) handle(pattern string, h HandlerFunc, opts ...routeOpt) {
	guest := len(opts) > 0 && opts[0].guest
	a.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		a.serve(w, r, h, guest)
	})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (a *App) serve(w http.ResponseWriter, r *http.Request, h HandlerFunc, guest bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	s := NewStore(a.DB)
	s.IP = clientIP(r)
	c := &Ctx{App: a, W: w, R: r, S: s, Sess: a.readSession(r), Prefs: copyMap(SettingDefaults)}
	setSecurityHeaders(w, false)

	defer func() {
		rec := recover()
		if rec == nil {
			return
		}
		a.recovered(c, rec)
	}()

	// load user
	if c.Sess.UID != 0 {
		u := getUserRow(s, c.Sess.UID)
		if u == nil || u.I("auth_version") != c.Sess.AV {
			c.Sess.UID, c.Sess.AV = 0, 0
		} else {
			c.User = u
			c.Prefs = AllSettings(s, c.UID())
			s.Loc = LoadLoc(c.Prefs["timezone"])
			EnsureDefaultCategories(s, c.UID())
			c.Unread = NotesUnreadCount(s, c.UID())
		}
	}

	// csrf for unsafe methods
	if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
		if err := r.ParseMultipartForm(maxBody); err != nil && err != http.ErrNotMultipart {
			if _, ok := err.(*http.MaxBytesError); ok || strings.Contains(err.Error(), "too large") {
				c.ErrorPage(413, "حجم فایل بیشتر از حد مجاز است.")
				return
			}
		}
		sub := r.PostFormValue("_csrf")
		if sub == "" || subtle.ConstantTimeCompare([]byte(c.CSRF()), []byte(sub)) != 1 {
			c.ErrorPage(419, "نشست این صفحه منقضی شده یا درخواست معتبر نیست. صفحه را دوباره باز کن و دوباره امتحان کن.")
			return
		}
	}

	if !guest && c.User == nil {
		c.Flash("برای ادامه ابتدا وارد حسابت شو.", "error")
		if r.Method == http.MethodGet {
			c.Redirect(URL("login", "next", c.URI()))
		} else {
			c.Redirect(URL("login"))
		}
		return
	}
	h(c)
	if !c.committed {
		c.finishSession()
		w.WriteHeader(http.StatusNoContent)
	}
}

func (a *App) recovered(c *Ctx, rec any) {
	if c.committed {
		log.Printf("panic after response: %v", rec)
		return
	}
	if err, ok := rec.(error); ok {
		if st := StatusOfError(err); st != 0 {
			msg := strings.Join(ErrorMessages(err), " ")
			if msg == "" {
				msg = "خطا در پردازش درخواست."
			}
			c.ErrorPage(st, msg)
			return
		}
	}
	rid := randHex(4)
	log.Printf("Unhandled exception [%s]: %v\n%s", rid, rec, debug.Stack())
	c.ErrorPage(500, "خطای داخلی برنامه. دوباره امتحان کن؛ اگر ادامه داشت کد پیگیری زیر را بده.", rid)
}

func setSecurityHeaders(w http.ResponseWriter, static bool) {
	h := w.Header()
	h.Set("Content-Security-Policy", csp)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	if !static {
		h.Set("Cache-Control", "no-store")
	}
}

func copyMap(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// ---------------------------------------------------------------- static + fallback

func (a *App) staticHandler() http.Handler {
	sub, _ := fs.Sub(assetFS, "static")
	fileServer := http.StripPrefix("/static/", http.FileServer(http.FS(sub)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setSecurityHeaders(w, true)
		if strings.Contains(r.URL.Path, "..") {
			http.NotFound(w, r)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}

// routes wires static files, the 404 page and every route in routes_*.go.
func (a *App) routes() {
	a.mux.Handle("GET /static/", a.staticHandler())
	a.handle("GET /healthz", func(c *Ctx) { c.Text(200, "ok") }, Guest)
	a.registerRoutes()
	// anything else -> styled 404
	a.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		a.serve(w, r, func(c *Ctx) { c.ErrorPage(404, "صفحه یا مورد درخواستی پیدا نشد.") }, true)
	})
}

// Run starts an HTTP server on addr and blocks.
func (a *App) Run(addr string) error {
	srv := &http.Server{Addr: addr, Handler: a.Handler(), ReadHeaderTimeout: 10 * time.Second}
	return srv.ListenAndServe()
}
