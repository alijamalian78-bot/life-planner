"""Accounts, sessions, CSRF, settings, activity log, rate limiting. Everything is scoped by user_id."""
import re
import secrets
import sqlite3
import time
from pathlib import Path

from flask import abort, g, request, session
from werkzeug.security import check_password_hash, generate_password_hash

import db
import lib
from lib import fa

PBKDF2 = "pbkdf2:sha256:260000"
MAX_PW_BYTES = 128
_DUMMY = None


# ----------------------------------------------------------------------------- errors
class AppError(Exception):
    status = 400


class ValidationError(AppError):
    status = 422

    def __init__(self, errors: dict):
        super().__init__("validation")
        self.errors = errors

    @classmethod
    def single(cls, field, message):
        return cls({field: [message]})

    def messages(self):
        return [m for ms in self.errors.values() for m in ms]


class ConflictError(AppError):
    status = 409


class AuthError(AppError):
    status = 401

    def __init__(self, message, status=401):
        super().__init__(message)
        self.status = status


class NotFound(AppError):
    status = 404


# ----------------------------------------------------------------------------- csrf
def csrf_token() -> str:
    if not session.get("csrf"):
        session["csrf"] = secrets.token_hex(16)
    return session["csrf"]


def csrf_valid(submitted) -> bool:
    return bool(submitted) and secrets.compare_digest(csrf_token(), str(submitted))


# ----------------------------------------------------------------------------- activity
ACTIVITY_LABELS = {
    "register": "ساخت حساب", "login": "ورود به حساب", "login_failed": "تلاش ناموفق برای ورود", "logout": "خروج از حساب",
    "profile_update": "ویرایش پروفایل", "password_change": "تغییر رمز عبور", "project_add": "ساخت پروژه",
    "project_delete": "حذف پروژه", "task_add": "افزودن کار", "task_done": "انجام کار", "task_undone": "بازگرداندن کار",
    "task_today": "برنامه‌ریزی کار برای امروز", "task_delete": "حذف کار", "task_edit": "ویرایش کار",
    "task_status": "تغییر وضعیت کار", "task_move": "جابه‌جایی کار", "category_add": "ساخت دسته‌بندی",
    "category_edit": "ویرایش دسته‌بندی", "category_delete": "حذف دسته‌بندی", "habit_add": "ساخت عادت",
    "habit_edit": "ویرایش عادت", "habit_delete": "حذف عادت", "habit_log": "ثبت انجام عادت", "tx_add": "ثبت تراکنش",
    "tx_delete": "حذف تراکنش", "assistant": "دستیار هوشمند", "settings": "تغییر تنظیمات", "avatar": "تغییر تصویر پروفایل",
}


def log_activity(user_id, action, detail=""):
    ip = request.remote_addr or "" if request else ""
    db.exe("INSERT INTO activity (user_id, action, detail, ip, created_at) VALUES (?,?,?,?,?)",
           (user_id, action, (detail or "")[:120], ip, lib.now()))
    if secrets.randbelow(25) == 0:
        db.exe("DELETE FROM activity WHERE user_id = ? AND id NOT IN "
               "(SELECT id FROM activity WHERE user_id = ? ORDER BY id DESC LIMIT 500)", (user_id, user_id))


def recent_activity(user_id, all_=False):
    return db.q("SELECT * FROM activity WHERE user_id = ? ORDER BY id DESC LIMIT ?", (user_id, 200 if all_ else 20))


def previous_login(user_id):
    return db.one("SELECT created_at, ip FROM activity WHERE user_id = ? AND action = 'login' "
                  "ORDER BY id DESC LIMIT 1 OFFSET 1", (user_id,))


# ----------------------------------------------------------------------------- rate limiting
WINDOW_SECONDS = 900
MAX_FAILS, MAX_FAILS_IP = 5, 30


def too_many(key, maximum):
    return (db.val("SELECT COUNT(*) FROM login_attempts WHERE ident = ? AND ts >= ?", (key, int(time.time()) - WINDOW_SECONDS)) or 0) >= maximum


def hit(key):
    db.exe("INSERT INTO login_attempts (ident, ts) VALUES (?, ?)", (key, int(time.time())))
    if secrets.randbelow(20) == 0:
        db.exe("DELETE FROM login_attempts WHERE ts < ?", (int(time.time()) - 86400,))


def clear_attempts(key):
    db.exe("DELETE FROM login_attempts WHERE ident = ?", (key,))


# ----------------------------------------------------------------------------- settings
SETTING_DEFAULTS = {"theme": "dark", "timezone": "", "time_format": "24", "notify_inapp": "1", "notify_overdue": "1",
                    "notify_habits": "1", "notify_browser": "1", "default_remind": ""}
COMMON_ZONES = ["Asia/Tehran", "Asia/Dubai", "Asia/Baghdad", "Asia/Kabul", "Asia/Tashkent", "Asia/Baku", "Asia/Karachi",
                "Asia/Kolkata", "Europe/Istanbul", "Europe/Moscow", "Europe/London", "Europe/Berlin", "Europe/Paris",
                "America/New_York", "America/Chicago", "America/Los_Angeles", "America/Toronto", "Australia/Sydney",
                "Asia/Tokyo", "UTC"]
REMINDERS = {0: "همان لحظه", 5: "۵ دقیقه قبل", 15: "۱۵ دقیقه قبل", 30: "۳۰ دقیقه قبل", 60: "۱ ساعت قبل",
             120: "۲ ساعت قبل", 1440: "۱ روز قبل", 2880: "۲ روز قبل"}


def setting_get(user_id, key):
    return db.val("SELECT value FROM user_settings WHERE user_id = ? AND key = ?", (user_id, key))


def setting_set(user_id, key, value):
    db.exe("INSERT INTO user_settings (user_id, key, value) VALUES (?,?,?) "
           "ON CONFLICT(user_id, key) DO UPDATE SET value = excluded.value", (user_id, key, value))


def all_settings(user_id) -> dict:
    out = dict(SETTING_DEFAULTS)
    for r in db.q("SELECT key, value FROM user_settings WHERE user_id = ?", (user_id,)):
        if r["key"] in out:
            out[r["key"]] = r["value"]
    return out


def setting_enabled(user_id, key) -> bool:
    return all_settings(user_id).get(key, "0") == "1"


def tz_valid(name: str) -> bool:
    try:
        from zoneinfo import ZoneInfo
        ZoneInfo(name)
        return True
    except Exception:
        return name in COMMON_ZONES      # no tzdata on this device: accept the list we offer


def save_settings(user_id, form):
    tz = (form.get("timezone") or "").strip()
    if tz and not tz_valid(tz):
        raise ValidationError.single("timezone", "منطقه‌ی زمانی معتبر نیست.")
    remind = (form.get("default_remind") or "").strip()
    if remind != "" and (not remind.isdigit() or int(remind) not in REMINDERS):
        remind = ""
    values = {
        "theme": "light" if form.get("theme") == "light" else "dark", "timezone": tz,
        "time_format": "12" if form.get("time_format") == "12" else "24",
        "notify_inapp": "1" if form.get("notify_inapp") else "0", "notify_overdue": "1" if form.get("notify_overdue") else "0",
        "notify_habits": "1" if form.get("notify_habits") else "0", "notify_browser": "1" if form.get("notify_browser") else "0",
        "default_remind": remind,
    }
    for k, v in values.items():
        setting_set(user_id, k, v)


# ----------------------------------------------------------------------------- avatar
MAX_AVATAR = 2 * 1024 * 1024


def avatar_dir() -> Path:
    d = db.data_dir() / "avatars"
    d.mkdir(parents=True, exist_ok=True)
    return d


def _sniff_image(data: bytes):
    """(ext, width, height) from the real bytes, or None. The client's file name / type is never trusted."""
    import struct
    if data[:8] == b"\x89PNG\r\n\x1a\n" and len(data) > 24:
        w, h = struct.unpack(">II", data[16:24])
        return "png", w, h
    if data[:2] == b"\xff\xd8":
        i = 2
        while i + 9 < len(data):
            if data[i] != 0xFF:
                i += 1
                continue
            marker = data[i + 1]
            if marker in (0xD8, 0x01) or 0xD0 <= marker <= 0xD7:
                i += 2
                continue
            seg = struct.unpack(">H", data[i + 2:i + 4])[0]
            if marker in (0xC0, 0xC1, 0xC2, 0xC3, 0xC5, 0xC6, 0xC7, 0xC9, 0xCA, 0xCB, 0xCD, 0xCE, 0xCF):
                h, w = struct.unpack(">HH", data[i + 5:i + 9])
                return "jpg", w, h
            i += 2 + seg
        return None
    if data[:4] == b"RIFF" and data[8:12] == b"WEBP" and len(data) > 30:
        kind = data[12:16]
        if kind == b"VP8X":
            w = 1 + int.from_bytes(data[24:27], "little")
            h = 1 + int.from_bytes(data[27:30], "little")
            return "webp", w, h
        if kind == b"VP8 ":
            w, h = struct.unpack("<HH", data[26:30])
            return "webp", w & 0x3FFF, h & 0x3FFF
        if kind == b"VP8L":
            b = data[21:25]
            bits = int.from_bytes(b, "little")
            return "webp", (bits & 0x3FFF) + 1, ((bits >> 14) & 0x3FFF) + 1
    return None


def save_avatar(user, file_storage):
    if file_storage is None or not file_storage.filename:
        raise ValidationError.single("avatar", "فایلی انتخاب نشده است.")
    data = file_storage.read(MAX_AVATAR + 1)
    if len(data) > MAX_AVATAR:
        raise ValidationError.single("avatar", "حجم تصویر بیشتر از ۲ مگابایت است.")
    info = _sniff_image(data)
    if not info or info[1] > 6000 or info[2] > 6000 or info[1] < 16 or info[2] < 16:
        raise ValidationError.single("avatar", "فقط تصویر JPG، PNG یا WebP (حداکثر ۶۰۰۰ پیکسل) پذیرفته می‌شود.")
    name = f"{user['id']}-{secrets.token_hex(8)}.{info[0]}"
    (avatar_dir() / name).write_bytes(data)
    _delete_avatar_file(user["avatar"])
    db.exe("UPDATE users SET avatar = ? WHERE id = ?", (name, user["id"]))


def remove_avatar(user):
    _delete_avatar_file(user["avatar"])
    db.exe("UPDATE users SET avatar = NULL WHERE id = ?", (user["id"],))


def _delete_avatar_file(name):
    if name and re.match(r"^\d+-[0-9a-f]{16}\.(jpg|png|webp)$", name):
        try:
            (avatar_dir() / name).unlink()
        except OSError:
            pass


def avatar_path(user):
    name = user["avatar"] or ""
    if not re.match(rf"^{int(user['id'])}-[0-9a-f]{{16}}\.(jpg|png|webp)$", name):
        return None
    p = avatar_dir() / name
    return p if p.is_file() else None


# ----------------------------------------------------------------------------- accounts
def hash_password(pw: str) -> str:
    return generate_password_hash(pw, method=PBKDF2)


def _dummy_hash():
    global _DUMMY
    if _DUMMY is None:
        _DUMMY = hash_password("dummy-password-1")
    return _DUMMY


def _identity_errors(username, email):
    errors = {}
    if not re.match(r"^[\w.\-]{3,30}$", username):
        errors["username"] = ["نام کاربری باید ۳ تا ۳۰ حرف باشد و فقط شامل حروف، عدد، «_»، «.» و «-» باشد."]
    if not email:
        errors["email"] = ["ایمیل را وارد کنید."]
    elif len(email) > 254 or not re.match(r"^[^@\s]+@[^@\s]+\.[^@\s]+$", email):
        errors["email"] = ["ایمیل معتبر نیست."]
    return errors


def _password_error(pw, username, email):
    if len(pw) < 8:
        return "رمز عبور باید حداقل ۸ نویسه باشد."
    if len(pw.encode()) > MAX_PW_BYTES:
        return f"رمز عبور خیلی طولانی است (حداکثر {MAX_PW_BYTES} بایت)."
    if not re.search(r"[^\W\d_]", pw) or not re.search(r"\d", pw):
        return "رمز عبور باید هم حرف و هم عدد داشته باشد."
    low = pw.lower()
    weak = ["password1", "password123", "qwerty123", "abc12345", "12345678a", "a1234567", "iloveyou1"]
    if low in weak or (username and low == username.lower()) or (email and low == email.lower()):
        return "این رمز عبور خیلی قابل‌حدس است؛ رمز دیگری انتخاب کن."
    return None


def get_user(user_id):
    return db.one("SELECT * FROM users WHERE id = ?", (user_id,))


def register(form):
    username = (form.get("username") or "").strip()
    email = (form.get("email") or "").strip().lower()
    full_name = (form.get("full_name") or "").strip()[:60]
    password = form.get("password") or ""
    ip_key = "reg|" + (request.remote_addr or "")
    if too_many(ip_key, 10):
        raise AuthError("تعداد تلاش برای ثبت‌نام از این شبکه زیاد بود. چند دقیقه بعد دوباره امتحان کن.", 429)
    hit(ip_key)
    errors = _identity_errors(username, email)
    e = _password_error(password, username, email)
    if e:
        errors.setdefault("password", []).append(e)
    if password != (form.get("password2") or ""):
        errors.setdefault("password2", []).append("تکرار رمز عبور با رمز عبور یکی نیست.")
    if errors:
        raise ValidationError(errors)
    pw_hash = hash_password(password)
    try:
        with db.transaction():
            first = db.val("SELECT COUNT(*) FROM users") == 0
            uid = db.insert("INSERT INTO users (username, email, full_name, password_hash, created_at, last_login_at) "
                            "VALUES (?,?,?,?,?,?)", (username, email, full_name, pw_hash, lib.now(), lib.now()))
            claimed = 0
            if first:
                claimed = db.exe("UPDATE tasks SET user_id = ? WHERE user_id IS NULL", (uid,))
    except sqlite3.IntegrityError:
        raise ConflictError("این نام کاربری یا ایمیل قبلاً ثبت شده است.")
    log_activity(uid, "register", "ساخت حساب جدید")
    return get_user(uid), claimed


def attempt_login(login, password):
    login = (login or "").strip()[:254]
    user_key = "u|" + login.lower()
    ip_key = "ip|" + (request.remote_addr or "")
    if too_many(user_key, MAX_FAILS) or too_many(ip_key, MAX_FAILS_IP):
        raise AuthError(f"تلاش‌های ناموفق زیاد بود. حدود {fa(WINDOW_SECONDS // 60)} دقیقه بعد دوباره امتحان کن.", 429)
    user = db.one("SELECT * FROM users WHERE username = ? OR email = ?", (login, login)) \
        if (login and len(password) <= 1024) else None
    # verify against a dummy hash for unknown users so the timing does not reveal whether the account exists
    ok = check_password_hash(user["password_hash"] if user else _dummy_hash(), password or "") and user is not None
    if ok:
        clear_attempts(user_key)
        db.exe("UPDATE users SET last_login_at = ? WHERE id = ?", (lib.now(), user["id"]))
        log_activity(user["id"], "login", "ورود موفق")
        return get_user(user["id"])
    hit(user_key)
    hit(ip_key)
    if user:
        log_activity(user["id"], "login_failed", "رمز عبور اشتباه")
    raise AuthError("نام کاربری/ایمیل یا رمز عبور اشتباه است.")


def _confirm_password(user, password, prefix=""):
    key = f"sens|{user['id']}"
    if too_many(key, MAX_FAILS):
        raise ValidationError.single("current_password", prefix + "تلاش‌های ناموفق زیاد بود. چند دقیقه بعد دوباره امتحان کن.")
    if not password or len(password) > 1024 or not check_password_hash(user["password_hash"], password):
        hit(key)
        raise ValidationError.single("current_password", prefix + "رمز عبور فعلی درست نیست.")
    clear_attempts(key)


def update_profile(user, form):
    username = (form.get("username") or "").strip()
    email = (form.get("email") or "").strip().lower()
    full_name = (form.get("full_name") or "").strip()[:60]
    errors = _identity_errors(username, email)
    if errors:
        raise ValidationError(errors)
    if email != (user["email"] or "").lower():
        _confirm_password(user, form.get("current_password") or "", "برای تغییر ایمیل: ")
    try:
        db.exe("UPDATE users SET username = ?, email = ?, full_name = ? WHERE id = ?", (username, email, full_name, user["id"]))
    except sqlite3.IntegrityError:
        raise ConflictError("این نام کاربری یا ایمیل قبلاً توسط حساب دیگری ثبت شده است.")
    log_activity(user["id"], "profile_update", "ویرایش اطلاعات پروفایل")


def change_password(user, form) -> int:
    _confirm_password(user, form.get("current_password") or "")
    new = form.get("new_password") or ""
    errors = {}
    e = _password_error(new, user["username"], user["email"])
    if e:
        errors["new_password"] = [e]
    if new != (form.get("new_password2") or ""):
        errors["new_password2"] = ["تکرار رمز جدید با آن یکی نیست."]
    if not errors and check_password_hash(user["password_hash"], new):
        errors["new_password"] = ["رمز جدید باید با رمز فعلی فرق داشته باشد."]
    if errors:
        raise ValidationError(errors)
    db.exe("UPDATE users SET password_hash = ?, auth_version = auth_version + 1 WHERE id = ?", (hash_password(new), user["id"]))
    log_activity(user["id"], "password_change", "رمز عبور تغییر کرد")
    return db.val("SELECT auth_version FROM users WHERE id = ?", (user["id"],))


def delete_account(user, password, confirmed):
    if not confirmed:
        raise ValidationError.single("confirm", "برای حذف حساب باید تیک تأیید را بزنی.")
    _confirm_password(user, password)
    _delete_avatar_file(user["avatar"])
    db.exe("DELETE FROM users WHERE id = ?", (user["id"],))


def ensure_default_categories(user_id):
    if setting_get(user_id, "cat_seeded") == "1":
        return
    if db.val("SELECT COUNT(*) FROM categories WHERE user_id = ?", (user_id,)) == 0:
        for i, d in enumerate(lib.CATEGORY_DEFAULTS):
            db.exe("INSERT INTO categories (user_id, name, icon, color, description, sort_order, created_at) VALUES (?,?,?,?,?,?,?)",
                   (user_id, d["name"], d["icon"], d["color"], d["description"], i + 1, lib.now()))
    setting_set(user_id, "cat_seeded", "1")
