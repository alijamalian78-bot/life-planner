package planner

// Accounts, settings, activity log, rate limiting, avatars. Everything is scoped by user_id.

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"mime/multipart"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// ----------------------------------------------------------------------------- activity

func randBelow(n int) int {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return int(binary.BigEndian.Uint32(b[:]) % uint32(n))
}

func LogActivity(s *Store, userID int, action, detail string) {
	if r := []rune(detail); len(r) > 120 {
		detail = string(r[:120])
	}
	s.Exec("INSERT INTO activity (user_id, action, detail, ip, created_at) VALUES (?,?,?,?,?)",
		userID, action, detail, s.IP, s.Stamp())
	if randBelow(25) == 0 {
		s.Exec("DELETE FROM activity WHERE user_id = ? AND id NOT IN "+
			"(SELECT id FROM activity WHERE user_id = ? ORDER BY id DESC LIMIT 500)", userID, userID)
	}
}

func RecentActivity(s *Store, userID int, all bool) []Row {
	limit := 20
	if all {
		limit = 200
	}
	return s.Q("SELECT * FROM activity WHERE user_id = ? ORDER BY id DESC LIMIT ?", userID, limit)
}

func PreviousLogin(s *Store, userID int) Row {
	return s.One("SELECT created_at, ip FROM activity WHERE user_id = ? AND action = 'login' "+
		"ORDER BY id DESC LIMIT 1 OFFSET 1", userID)
}

// ----------------------------------------------------------------------------- rate limiting
const (
	WindowSeconds = 900
	MaxFails      = 5
	MaxFailsIP    = 30
)

func TooMany(s *Store, key string, maximum int) bool {
	return s.ValInt("SELECT COUNT(*) FROM login_attempts WHERE ident = ? AND ts >= ?", key, int(time.Now().Unix())-WindowSeconds) >= maximum
}

func Hit(s *Store, key string) {
	s.Exec("INSERT INTO login_attempts (ident, ts) VALUES (?, ?)", key, int(time.Now().Unix()))
	if randBelow(20) == 0 {
		s.Exec("DELETE FROM login_attempts WHERE ts < ?", int(time.Now().Unix())-86400)
	}
}

func ClearAttempts(s *Store, key string) {
	s.Exec("DELETE FROM login_attempts WHERE ident = ?", key)
}

// ----------------------------------------------------------------------------- settings

func SettingGet(s *Store, userID int, key string) (string, bool) {
	v := s.Val("SELECT value FROM user_settings WHERE user_id = ? AND key = ?", userID, key)
	if v == nil {
		return "", false
	}
	return toStr(v), true
}

func SettingSet(s *Store, userID int, key, value string) {
	s.Exec("INSERT INTO user_settings (user_id, key, value) VALUES (?,?,?) "+
		"ON CONFLICT(user_id, key) DO UPDATE SET value = excluded.value", userID, key, value)
}

func AllSettings(s *Store, userID int) map[string]string {
	out := copyMap(SettingDefaults)
	for _, r := range s.Q("SELECT key, value FROM user_settings WHERE user_id = ?", userID) {
		if _, ok := out[r.S("key")]; ok {
			out[r.S("key")] = r.S("value")
		}
	}
	return out
}

func SettingEnabled(s *Store, userID int, key string) bool {
	return AllSettings(s, userID)[key] == "1"
}

func TzValid(name string) bool {
	if _, err := time.LoadLocation(name); err == nil {
		return true
	}
	for _, z := range CommonZones {
		if z == name {
			return true
		}
	}
	return false
}

func SaveSettings(s *Store, userID int, form url.Values) error {
	tz := strings.TrimSpace(form.Get("timezone"))
	if tz != "" && !TzValid(tz) {
		return NewValidation("timezone", "منطقه‌ی زمانی معتبر نیست.")
	}
	remind := strings.TrimSpace(form.Get("default_remind"))
	if remind != "" {
		n, err := strconv.Atoi(remind)
		_, ok := ReminderLabel(n)
		if err != nil || !isDigits(remind) || !ok {
			remind = ""
		}
	}
	flag := func(k string) string {
		if form.Get(k) != "" {
			return "1"
		}
		return "0"
	}
	theme := "dark"
	if form.Get("theme") == "light" {
		theme = "light"
	}
	tf := "24"
	if form.Get("time_format") == "12" {
		tf = "12"
	}
	vals := [][2]string{{"theme", theme}, {"timezone", tz}, {"time_format", tf}, {"notify_inapp", flag("notify_inapp")},
		{"notify_overdue", flag("notify_overdue")}, {"notify_habits", flag("notify_habits")},
		{"notify_browser", flag("notify_browser")}, {"default_remind", remind}}
	for _, kv := range vals {
		SettingSet(s, userID, kv[0], kv[1])
	}
	return nil
}

func isDigits(t string) bool {
	if t == "" {
		return false
	}
	for _, r := range t {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ----------------------------------------------------------------------------- avatar
const MaxAvatar = 2 * 1024 * 1024

func AvatarDir() string {
	d := filepath.Join(DataDir(), "avatars")
	_ = os.MkdirAll(d, 0o755)
	return d
}

// sniffImage returns (ext, width, height) from the real bytes; ok=false when it is not PNG/JPEG/WebP.
func sniffImage(data []byte) (ext string, w, h int, ok bool) {
	if len(data) > 24 && string(data[:8]) == "\x89PNG\r\n\x1a\n" {
		return "png", int(binary.BigEndian.Uint32(data[16:20])), int(binary.BigEndian.Uint32(data[20:24])), true
	}
	if len(data) >= 2 && data[0] == 0xFF && data[1] == 0xD8 {
		i := 2
		for i+9 < len(data) {
			if data[i] != 0xFF {
				i++
				continue
			}
			m := data[i+1]
			if m == 0xD8 || m == 0x01 || (m >= 0xD0 && m <= 0xD7) {
				i += 2
				continue
			}
			seg := int(binary.BigEndian.Uint16(data[i+2 : i+4]))
			switch m {
			case 0xC0, 0xC1, 0xC2, 0xC3, 0xC5, 0xC6, 0xC7, 0xC9, 0xCA, 0xCB, 0xCD, 0xCE, 0xCF:
				hh := int(binary.BigEndian.Uint16(data[i+5 : i+7]))
				ww := int(binary.BigEndian.Uint16(data[i+7 : i+9]))
				return "jpg", ww, hh, true
			}
			i += 2 + seg
		}
		return "", 0, 0, false
	}
	if len(data) > 30 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		switch string(data[12:16]) {
		case "VP8X":
			h = 1 + (int(data[27]) | int(data[28])<<8 | int(data[29])<<16)
			w = 1 + (int(data[24]) | int(data[25])<<8 | int(data[26])<<16)
			return "webp", w, h, true
		case "VP8 ":
			return "webp", int(binary.LittleEndian.Uint16(data[26:28])) & 0x3FFF, int(binary.LittleEndian.Uint16(data[28:30])) & 0x3FFF, true
		case "VP8L":
			bits := int(binary.LittleEndian.Uint32(data[21:25]))
			return "webp", (bits & 0x3FFF) + 1, ((bits >> 14) & 0x3FFF) + 1, true
		}
	}
	return "", 0, 0, false
}

func SaveAvatar(s *Store, user Row, fh *multipart.FileHeader) error {
	if fh == nil || fh.Filename == "" {
		return NewValidation("avatar", "فایلی انتخاب نشده است.")
	}
	f, err := fh.Open()
	if err != nil {
		return NewValidation("avatar", "فایلی انتخاب نشده است.")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxAvatar+1))
	if err != nil {
		return NewValidation("avatar", "فایلی انتخاب نشده است.")
	}
	if len(data) > MaxAvatar {
		return NewValidation("avatar", "حجم تصویر بیشتر از ۲ مگابایت است.")
	}
	ext, w, h, ok := sniffImage(data)
	if !ok || w > 6000 || h > 6000 || w < 16 || h < 16 {
		return NewValidation("avatar", "فقط تصویر JPG، PNG یا WebP (حداکثر ۶۰۰۰ پیکسل) پذیرفته می‌شود.")
	}
	tok := make([]byte, 8)
	_, _ = rand.Read(tok)
	name := fmt.Sprintf("%d-%s.%s", user.I("id"), hex.EncodeToString(tok), ext)
	if err := os.WriteFile(filepath.Join(AvatarDir(), name), data, 0o644); err != nil {
		panic(err)
	}
	deleteAvatarFile(user.S("avatar"))
	s.Exec("UPDATE users SET avatar = ? WHERE id = ?", name, user.I("id"))
	return nil
}

func RemoveAvatar(s *Store, user Row) {
	deleteAvatarFile(user.S("avatar"))
	s.Exec("UPDATE users SET avatar = NULL WHERE id = ?", user.I("id"))
}

var avatarNameRe = regexp.MustCompile(`^\d+-[0-9a-f]{16}\.(jpg|png|webp)$`)

func deleteAvatarFile(name string) {
	if name != "" && avatarNameRe.MatchString(name) {
		_ = os.Remove(filepath.Join(AvatarDir(), name))
	}
}

// AvatarPath returns the file path of the user's avatar, or "" when there is none.
func AvatarPath(user Row) string {
	name := user.S("avatar")
	re := regexp.MustCompile(fmt.Sprintf(`^%d-[0-9a-f]{16}\.(jpg|png|webp)$`, user.I("id")))
	if !re.MatchString(name) {
		return ""
	}
	p := filepath.Join(AvatarDir(), name)
	if st, err := os.Stat(p); err != nil || st.IsDir() {
		return ""
	}
	return p
}

// ----------------------------------------------------------------------------- accounts
var (
	dummyOnce sync.Once
	dummyHash string
)

func getDummyHash() string {
	dummyOnce.Do(func() { dummyHash = HashPassword("dummy-password-1") })
	return dummyHash
}

var usernameRe = regexp.MustCompile(`^[\p{L}\p{N}_.\-]{3,30}$`)
var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

func identityErrors(username, email string) map[string][]string {
	errs := map[string][]string{}
	if !usernameRe.MatchString(username) {
		errs["username"] = []string{"نام کاربری باید ۳ تا ۳۰ حرف باشد و فقط شامل حروف، عدد، «_»، «.» و «-» باشد."}
	}
	if email == "" {
		errs["email"] = []string{"ایمیل را وارد کنید."}
	} else if len(email) > 254 || !emailRe.MatchString(email) {
		errs["email"] = []string{"ایمیل معتبر نیست."}
	}
	return errs
}

var weakPasswords = map[string]bool{"password1": true, "password123": true, "qwerty123": true, "abc12345": true,
	"12345678a": true, "a1234567": true, "iloveyou1": true}

func passwordError(pw, username, email string) string {
	if utf8.RuneCountInString(pw) < 8 {
		return "رمز عبور باید حداقل ۸ نویسه باشد."
	}
	if len(pw) > MaxPwBytes {
		return fmt.Sprintf("رمز عبور خیلی طولانی است (حداکثر %d بایت).", MaxPwBytes)
	}
	hasLetter, hasDigit := false, false
	for _, r := range pw {
		if unicode.IsLetter(r) {
			hasLetter = true
		}
		if unicode.IsDigit(r) {
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return "رمز عبور باید هم حرف و هم عدد داشته باشد."
	}
	low := strings.ToLower(pw)
	if weakPasswords[low] || (username != "" && low == strings.ToLower(username)) || (email != "" && low == strings.ToLower(email)) {
		return "این رمز عبور خیلی قابل‌حدس است؛ رمز دیگری انتخاب کن."
	}
	return ""
}

func getUserRow(s *Store, userID int) Row {
	return s.One("SELECT * FROM users WHERE id = ?", userID)
}

// GetUser returns the user row or nil.
func GetUser(s *Store, userID int) Row { return getUserRow(s, userID) }

func clip(t string, n int) string {
	if r := []rune(t); len(r) > n {
		return string(r[:n])
	}
	return t
}

// Register creates an account; claimed is true when the first user adopted orphan tasks.
func Register(s *Store, form map[string]string) (Row, bool, error) {
	username := strings.TrimSpace(form["username"])
	email := strings.ToLower(strings.TrimSpace(form["email"]))
	fullName := clip(strings.TrimSpace(form["full_name"]), 60)
	password := form["password"]
	ipKey := "reg|" + s.IP
	if TooMany(s, ipKey, 10) {
		return nil, false, NewAuthError("تعداد تلاش برای ثبت‌نام از این شبکه زیاد بود. چند دقیقه بعد دوباره امتحان کن.", 429)
	}
	Hit(s, ipKey)
	errs := identityErrors(username, email)
	if e := passwordError(password, username, email); e != "" {
		errs["password"] = append(errs["password"], e)
	}
	if password != form["password2"] {
		errs["password2"] = append(errs["password2"], "تکرار رمز عبور با رمز عبور یکی نیست.")
	}
	if len(errs) > 0 {
		return nil, false, &ValidationError{Errors: errs}
	}
	pwHash := HashPassword(password)
	var uid, claimed int
	err := s.Tx(func() error {
		first := s.ValInt("SELECT COUNT(*) FROM users") == 0
		id, err := s.TryInsert("INSERT INTO users (username, email, full_name, password_hash, created_at, last_login_at) VALUES (?,?,?,?,?,?)",
			username, email, fullName, pwHash, s.Stamp(), s.Stamp())
		if err != nil {
			return err
		}
		uid = id
		if first {
			claimed = s.Exec("UPDATE tasks SET user_id = ? WHERE user_id IS NULL", uid)
		}
		return nil
	})
	if err != nil {
		if IsConstraint(err) {
			return nil, false, &ConflictError{Msg: "این نام کاربری یا ایمیل قبلاً ثبت شده است."}
		}
		panic(dbError{err})
	}
	LogActivity(s, uid, "register", "ساخت حساب جدید")
	return getUserRow(s, uid), claimed > 0, nil
}

func AttemptLogin(s *Store, login, password string) (Row, error) {
	login = clip(strings.TrimSpace(login), 254)
	userKey := "u|" + strings.ToLower(login)
	ipKey := "ip|" + s.IP
	if TooMany(s, userKey, MaxFails) || TooMany(s, ipKey, MaxFailsIP) {
		return nil, NewAuthError(fmt.Sprintf("تلاش‌های ناموفق زیاد بود. حدود %s دقیقه بعد دوباره امتحان کن.", Fa(WindowSeconds/60)), 429)
	}
	var user Row
	if login != "" && len(password) <= 1024 {
		user = s.One("SELECT * FROM users WHERE username = ? OR email = ?", login, login)
	}
	hash := getDummyHash()
	if user != nil {
		hash = user.S("password_hash")
	}
	ok := CheckPassword(hash, password) && user != nil
	if ok {
		ClearAttempts(s, userKey)
		s.Exec("UPDATE users SET last_login_at = ? WHERE id = ?", s.Stamp(), user.I("id"))
		LogActivity(s, user.I("id"), "login", "ورود موفق")
		return getUserRow(s, user.I("id")), nil
	}
	Hit(s, userKey)
	Hit(s, ipKey)
	if user != nil {
		LogActivity(s, user.I("id"), "login_failed", "رمز عبور اشتباه")
	}
	return nil, NewAuthError("نام کاربری/ایمیل یا رمز عبور اشتباه است.")
}

func confirmPassword(s *Store, user Row, password, prefix string) error {
	key := fmt.Sprintf("sens|%d", user.I("id"))
	if TooMany(s, key, MaxFails) {
		return NewValidation("current_password", prefix+"تلاش‌های ناموفق زیاد بود. چند دقیقه بعد دوباره امتحان کن.")
	}
	if password == "" || len(password) > 1024 || !CheckPassword(user.S("password_hash"), password) {
		Hit(s, key)
		return NewValidation("current_password", prefix+"رمز عبور فعلی درست نیست.")
	}
	ClearAttempts(s, key)
	return nil
}

func UpdateProfile(s *Store, user Row, form map[string]string) error {
	username := strings.TrimSpace(form["username"])
	email := strings.ToLower(strings.TrimSpace(form["email"]))
	fullName := clip(strings.TrimSpace(form["full_name"]), 60)
	if errs := identityErrors(username, email); len(errs) > 0 {
		return &ValidationError{Errors: errs}
	}
	if email != strings.ToLower(user.S("email")) {
		if err := confirmPassword(s, user, form["current_password"], "برای تغییر ایمیل: "); err != nil {
			return err
		}
	}
	if _, err := s.TryExec("UPDATE users SET username = ?, email = ?, full_name = ? WHERE id = ?", username, email, fullName, user.I("id")); err != nil {
		if IsConstraint(err) {
			return &ConflictError{Msg: "این نام کاربری یا ایمیل قبلاً توسط حساب دیگری ثبت شده است."}
		}
		panic(dbError{err})
	}
	LogActivity(s, user.I("id"), "profile_update", "ویرایش اطلاعات پروفایل")
	return nil
}

// ChangePassword returns the new auth_version (the caller re-signs the session with it).
func ChangePassword(s *Store, user Row, form map[string]string) (int, error) {
	if err := confirmPassword(s, user, form["current_password"], ""); err != nil {
		return 0, err
	}
	nw := form["new_password"]
	errs := map[string][]string{}
	if e := passwordError(nw, user.S("username"), user.S("email")); e != "" {
		errs["new_password"] = []string{e}
	}
	if nw != form["new_password2"] {
		errs["new_password2"] = []string{"تکرار رمز جدید با آن یکی نیست."}
	}
	if len(errs) == 0 && CheckPassword(user.S("password_hash"), nw) {
		errs["new_password"] = []string{"رمز جدید باید با رمز فعلی فرق داشته باشد."}
	}
	if len(errs) > 0 {
		return 0, &ValidationError{Errors: errs}
	}
	s.Exec("UPDATE users SET password_hash = ?, auth_version = auth_version + 1 WHERE id = ?", HashPassword(nw), user.I("id"))
	LogActivity(s, user.I("id"), "password_change", "رمز عبور تغییر کرد")
	return s.ValInt("SELECT auth_version FROM users WHERE id = ?", user.I("id")), nil
}

func DeleteAccount(s *Store, user Row, password string, confirmed bool) error {
	if !confirmed {
		return NewValidation("confirm", "برای حذف حساب باید تیک تأیید را بزنی.")
	}
	if err := confirmPassword(s, user, password, ""); err != nil {
		return err
	}
	deleteAvatarFile(user.S("avatar"))
	s.Exec("DELETE FROM users WHERE id = ?", user.I("id"))
	return nil
}

func EnsureDefaultCategories(s *Store, userID int) {
	if v, _ := SettingGet(s, userID, "cat_seeded"); v == "1" {
		return
	}
	if s.ValInt("SELECT COUNT(*) FROM categories WHERE user_id = ?", userID) == 0 {
		for i, d := range CategoryDefaults {
			s.Exec("INSERT INTO categories (user_id, name, icon, color, description, sort_order, created_at) VALUES (?,?,?,?,?,?,?)",
				userID, d["name"], d["icon"], d["color"], d["description"], i+1, s.Stamp())
		}
	}
	SettingSet(s, userID, "cat_seeded", "1")
}
