"""Pure helpers: Jalali dates, formatting, constants, recurrence, schedule conflicts, SVG charts.
No Flask / database code in here, so it is easy to unit-test."""
import math
import re
from datetime import date, datetime, timedelta

from markupsafe import Markup, escape

DIGITS_FA = str.maketrans("0123456789", "۰۱۲۳۴۵۶۷۸۹")
DIGITS_TO_LATIN = str.maketrans("۰۱۲۳۴۵۶۷۸۹٠١٢٣٤٥٦٧٨٩", "01234567890123456789")

MONTHS = ["فروردین", "اردیبهشت", "خرداد", "تیر", "مرداد", "شهریور",
          "مهر", "آبان", "آذر", "دی", "بهمن", "اسفند"]
WEEKDAYS = ["شنبه", "یکشنبه", "دوشنبه", "سه‌شنبه", "چهارشنبه", "پنجشنبه", "جمعه"]  # Saturday first


def fa(value) -> str:
    return str(value).translate(DIGITS_FA)


# ----------------------------------------------------------------------------- Jalali
def g2j(gy: int, gm: int, gd: int):
    gdm = [0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334]
    gy2 = gy + 1 if gm > 2 else gy
    days = (355666 + 365 * gy + (gy2 + 3) // 4 - (gy2 + 99) // 100
            + (gy2 + 399) // 400 + gd + gdm[gm - 1])
    jy = -1595 + 33 * (days // 12053)
    days %= 12053
    jy += 4 * (days // 1461)
    days %= 1461
    if days > 365:
        jy += (days - 1) // 365
        days = (days - 1) % 365
    if days < 186:
        jm = 1 + days // 31
        jd = 1 + days % 31
    else:
        jm = 7 + (days - 186) // 30
        jd = 1 + (days - 186) % 30
    return jy, jm, jd


def j2g(jy: int, jm: int, jd: int):
    jy += 1595
    days = (-355668 + 365 * jy + (jy // 33) * 8 + (jy % 33 + 3) // 4 + jd
            + ((jm - 1) * 31 if jm < 7 else (jm - 7) * 30 + 186))
    gy = 400 * (days // 146097)
    days %= 146097
    if days > 36524:
        days -= 1
        gy += 100 * (days // 36524)
        days %= 36524
        if days >= 365:
            days += 1
    gy += 4 * (days // 1461)
    days %= 1461
    if days > 365:
        gy += (days - 1) // 365
        days = (days - 1) % 365
    gd = days + 1
    leap = (gy % 4 == 0 and gy % 100 != 0) or gy % 400 == 0
    sal = [0, 31, 29 if leap else 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31]
    gm = 0
    while gm < 13 and gd > sal[gm]:
        gd -= sal[gm]
        gm += 1
    return gy, gm, gd


def month_length(jy: int, jm: int) -> int:
    if jm <= 6:
        return 31
    if jm <= 11:
        return 30
    return 30 if g2j(*j2g(jy, 12, 30)) == (jy, 12, 30) else 29


def from_iso(iso: str):
    y, m, d = (int(x) for x in iso.split("-"))
    return g2j(y, m, d)


def to_iso(jy: int, jm: int, jd: int) -> str:
    y, m, d = j2g(jy, jm, jd)
    return f"{y:04d}-{m:02d}-{d:02d}"


# ----------------------------------------------------------------------------- formatting
def jdate(iso) -> str:
    if not iso:
        return ""
    y, m, d = from_iso(iso)
    return fa(f"{y:04d}/{m:02d}/{d:02d}")


def jdatetime(ts) -> str:
    if not ts:
        return ""
    return jdate(ts[:10]) + " " + fa(ts[11:16])


def parse_jalali(text):
    """'۱۴۰۵/۰۸/۱۵' -> ISO date; '' -> None; garbage -> ValueError."""
    text = (text or "").strip().translate(DIGITS_TO_LATIN)
    if text == "":
        return None
    m = re.match(r"^(\d{4})[/\-.](\d{1,2})[/\-.](\d{1,2})$", text)
    if not m:
        raise ValueError("bad date")
    jy, jm, jd = (int(x) for x in m.groups())
    if jy < 1300 or jy > 1600 or jm < 1 or jm > 12 or jd < 1 or jd > month_length(jy, jm):
        raise ValueError("bad date")
    return to_iso(jy, jm, jd)


_TZ = None


def set_tz(name: str):
    """Per-request time zone chosen in Settings ('' = server's own). Falls back silently if tzdata is missing."""
    global _TZ
    _TZ = None
    if name:
        try:
            from zoneinfo import ZoneInfo
            _TZ = ZoneInfo(name)
        except Exception:
            _TZ = None


def now_dt() -> datetime:
    return datetime.now(_TZ).replace(tzinfo=None) if _TZ else datetime.now()


def today() -> str:
    return now_dt().date().isoformat()


def now() -> str:
    return now_dt().strftime("%Y-%m-%d %H:%M:%S")


def money(n) -> str:
    return fa(f"{int(n):,}".replace(",", "٬")) + " تومان"


def clock(hhmm, fmt="24") -> str:
    if not hhmm:
        return ""
    if fmt == "12":
        h = int(hhmm[:2])
        suffix = "ب.ظ" if h >= 12 else "ق.ظ"
        h = h % 12 or 12
        return fa(f"{h}:{hhmm[3:5]}") + " " + suffix
    return fa(hhmm[:5])


def duration(minutes) -> str:
    if not minutes:
        return ""
    h, m = divmod(int(minutes), 60)
    return fa((f"{h} ساعت" if h else "") + (" و " if h and m else "") + (f"{m} دقیقه" if m else ""))


# ----------------------------------------------------------------------------- constants
CATEGORY_DEFAULTS = [
    {"name": "شخصی", "icon": "🧑", "color": "#22d3ee", "description": "فعالیت‌های شخصی"},
    {"name": "تحصیل و آموزش", "icon": "🎓", "color": "#6366f1", "description": "درس، دوره و یادگیری"},
    {"name": "شغل و کسب‌وکار", "icon": "💼", "color": "#3b82f6", "description": "کار، پروژه و جلسه"},
    {"name": "سلامت و ورزش", "icon": "💪", "color": "#34d399", "description": "ورزش، تغذیه و سلامت"},
    {"name": "روابط اجتماعی", "icon": "🤝", "color": "#a78bfa", "description": "خانواده، دوستان و مناسبت‌ها"},
    {"name": "خانه و مسئولیت‌ها", "icon": "🏠", "color": "#0ea5e9", "description": "کارهای خانه و مسئولیت‌ها"},
    {"name": "امور مالی و اداری", "icon": "🧾", "color": "#f59e0b", "description": "پرداخت‌ها و کارهای اداری"},
    {"name": "تفریح و سرگرمی", "icon": "🎮", "color": "#ec4899", "description": "استراحت و سرگرمی"},
]
ICONS = ["🧑", "🎓", "💼", "💪", "🤝", "🏠", "🧾", "🎮", "📚", "✈️", "🛒", "🎨", "🎵", "🍎", "🚗", "🐾", "💡", "🧘", "📞", "⭐", "🔧", "🌱", "💰", "📌"]
COLORS = ["#3b82f6", "#22d3ee", "#6366f1", "#06b6d4", "#0ea5e9", "#8b5cf6", "#14b8a6", "#34d399", "#f59e0b", "#fb923c", "#ec4899", "#ff6b81"]
PRIORITIES = {
    1: {"code": "P1", "label": "بحرانی", "en": "Critical", "color": "#ff6b81", "desc": "بسیار مهم و فوری"},
    2: {"code": "P2", "label": "بالا", "en": "High", "color": "#fb923c", "desc": "مهم و با ارزش بالا"},
    3: {"code": "P3", "label": "معمولی", "en": "Normal", "color": "#3b82f6", "desc": "معمولی و قابل برنامه‌ریزی"},
    4: {"code": "P4", "label": "کم", "en": "Low", "color": "#94a3b8", "desc": "کم‌اهمیت و قابل انتقال"},
}
STATUSES = {
    "todo": {"label": "انجام‌نشده", "en": "To Do", "color": "#94a3b8"},
    "in_progress": {"label": "در حال انجام", "en": "In Progress", "color": "#3b82f6"},
    "completed": {"label": "تکمیل‌شده", "en": "Completed", "color": "#34d399"},
    "cancelled": {"label": "لغوشده", "en": "Cancelled", "color": "#f87171"},
}
OPEN_STATUSES = ("todo", "in_progress")
REPEAT_TYPES = {
    "none": "بدون تکرار", "daily": "روزانه", "weekly": "هفتگی", "monthly": "ماهانه",
    "yearly": "سالانه", "weekdays": "روزهای انتخابی هفته", "interval": "هر چند روز یک‌بار",
}
HEX_RE = re.compile(r"^#[0-9a-fA-F]{6}$")


def valid_color(c: str) -> bool:
    return bool(HEX_RE.match(c or ""))


# ----------------------------------------------------------------------------- recurrence
def parse_days(days) -> list:
    parts = days if isinstance(days, (list, tuple)) else str(days or "").split(",")
    out = set()
    for p in parts:
        p = str(p).strip()
        if p.isdigit() and 0 <= int(p) <= 6:
            out.add(int(p))
    return sorted(out)


def weekday(iso: str) -> int:
    """Saturday = 0 ... Friday = 6."""
    return (date.fromisoformat(iso).isoweekday() + 1) % 7


def add_days(iso: str, n: int) -> str:
    return (date.fromisoformat(iso) + timedelta(days=n)).isoformat()


def diff_days(a: str, b: str) -> int:
    return (date.fromisoformat(b) - date.fromisoformat(a)).days


def add_jalali_months(iso: str, months: int) -> str:
    jy, jm, jd = from_iso(iso)
    total = jy * 12 + (jm - 1) + months
    ny, nm = divmod(total, 12)
    nm += 1
    return to_iso(ny, nm, min(jd, month_length(ny, nm)))


def next_occurrence(frm: str, rtype: str, every: int, days=()):
    every = max(1, min(365, int(every or 1)))
    if rtype in ("daily", "interval"):
        return add_days(frm, every)
    if rtype == "weekly":
        return add_days(frm, 7 * every)
    if rtype == "monthly":
        return add_jalali_months(frm, every)
    if rtype == "yearly":
        return add_jalali_months(frm, 12 * every)
    if rtype == "weekdays":
        if not days:
            return None
        for i in range(1, 8):
            d = add_days(frm, i)
            if weekday(d) in days:
                return d
    return None


# ----------------------------------------------------------------------------- schedule
DEFAULT_MINUTES = 30


def parse_time(text):
    text = (text or "").strip().translate(DIGITS_TO_LATIN)
    if text == "":
        return None
    m = re.match(r"^([01]?\d|2[0-3]):([0-5]\d)$", text)
    if not m:
        raise ValueError("bad time")
    return f"{int(m.group(1)):02d}:{int(m.group(2)):02d}"


def minutes(hhmm: str) -> int:
    return int(hhmm[:2]) * 60 + int(hhmm[3:5])


def hhmm(mins: int) -> str:
    mins = max(0, min(1439, mins))
    return f"{mins // 60:02d}:{mins % 60:02d}"


def conflicts(tasks) -> list:
    timed = [t for t in tasks if t["start_time"] and t["status"] in OPEN_STATUSES]
    timed.sort(key=lambda t: (t["due_date"] or "", t["start_time"]))
    pairs = []
    n = len(timed)
    for i in range(n):
        a_end = minutes(timed[i]["start_time"]) + (timed[i]["duration_min"] or DEFAULT_MINUTES)
        for j in range(i + 1, n):
            if (timed[j]["due_date"] or "") != (timed[i]["due_date"] or ""):
                break
            if minutes(timed[j]["start_time"]) >= a_end:
                break
            pairs.append((timed[i], timed[j]))
    return pairs


def conflict_ids(pairs) -> set:
    ids = set()
    for a, b in pairs:
        ids.add(a["id"])
        ids.add(b["id"])
    return ids


# ----------------------------------------------------------------------------- charts (SVG, no JS)
def _e(s) -> str:
    return str(escape(str(s)))


def _num(x) -> str:
    x = round(x, 2)
    return str(int(x)) if x == int(x) else str(x)


def _nice_max(mx: float) -> int:
    if mx <= 4:
        return 4
    p = 10 ** int(math.floor(math.log10(mx)))
    for m in (1, 2, 2.5, 5, 10):
        if mx <= m * p:
            return int(math.ceil(m * p))
    return int(math.ceil(mx))


def chart_bars(labels, series, unit="", height=200) -> Markup:
    n = len(labels)
    if n == 0 or not series:
        return Markup('<p class="empty">داده‌ای برای نمایش نیست.</p>')
    w, pad_l, pad_b, pad_t = 640, 34, 28, 10
    plot_h = height - pad_b - pad_t
    mx = max([0] + [v for s in series for v in s["values"]])
    top = _nice_max(float(mx))
    slot = (w - pad_l) / n
    group = len(series)
    bw = max(4, min(26, slot * 0.72 / group))
    svg = f'<svg class="chart" viewBox="0 0 {w} {height}" role="img" preserveAspectRatio="xMidYMid meet">'
    for i in range(5):
        y = pad_t + plot_h - plot_h * i / 4
        svg += (f'<line x1="{pad_l}" x2="{w}" y1="{_num(y)}" y2="{_num(y)}" class="grid-line"/>'
                f'<text x="{pad_l - 6}" y="{_num(y + 4)}" class="axis" text-anchor="end">{fa(round(top * i / 4))}</text>')
    for i, label in enumerate(labels):
        cx = pad_l + slot * (i + 0.5)
        for k, s in enumerate(series):
            v = float(s["values"][i]) if i < len(s["values"]) else 0.0
            h = plot_h * v / top if top else 0
            x = cx - group * bw / 2 + k * bw
            svg += (f'<rect x="{_num(x)}" y="{_num(pad_t + plot_h - h)}" width="{_num(bw - 2)}" height="{_num(h)}" rx="3" '
                    f'fill="{_e(s["color"])}"><title>{_e(s["name"] + " · " + label + ": " + fa(round(v)) + unit)}</title></rect>')
        svg += f'<text x="{_num(cx)}" y="{height - 8}" class="axis" text-anchor="middle">{_e(label)}</text>'
    return Markup(svg + "</svg>")


def chart_donut(segments, center="", sub="") -> Markup:
    total = sum(float(s["value"]) for s in segments)
    r = 52
    c = 2 * math.pi * r
    svg = f'<svg class="donut" viewBox="0 0 140 140" role="img"><circle cx="70" cy="70" r="{r}" class="donut-bg"/>'
    if total > 0:
        offset = 0.0
        for s in segments:
            ln = c * float(s["value"]) / total
            if ln <= 0:
                continue
            svg += (f'<circle cx="70" cy="70" r="{r}" fill="none" stroke="{_e(s["color"])}" stroke-width="16" '
                    f'stroke-dasharray="{_num(ln)} {_num(c - ln)}" stroke-dashoffset="{_num(-offset)}" transform="rotate(-90 70 70)">'
                    f'<title>{_e(s["label"] + ": " + fa(round(float(s["value"]))))}</title></circle>')
            offset += ln
    svg += f'<text x="70" y="{70 if sub else 76}" text-anchor="middle" class="donut-num">{_e(center)}</text>'
    if sub:
        svg += f'<text x="70" y="88" text-anchor="middle" class="axis">{_e(sub)}</text>'
    return Markup(svg + "</svg>")


def chart_line(labels, values, color="var(--accent)", unit="", height=180) -> Markup:
    n = len(values)
    if n < 2:
        return Markup('<p class="empty">داده‌ی کافی نیست.</p>')
    w, pad_l, pad_b, pad_t = 640, 34, 26, 12
    plot_h = height - pad_b - pad_t
    top = _nice_max(float(max(values)))
    step = (w - pad_l - 10) / (n - 1)
    pts = [(round(pad_l + i * step, 1), round(pad_t + plot_h - plot_h * float(v) / top, 1)) for i, v in enumerate(values)]
    d = "M" + " L".join(f"{_num(x)} {_num(y)}" for x, y in pts)
    area = f"{d} L{_num(pts[-1][0])} {pad_t + plot_h} L{_num(pts[0][0])} {pad_t + plot_h} Z"
    svg = f'<svg class="chart" viewBox="0 0 {w} {height}" role="img">'
    for i in range(5):
        y = pad_t + plot_h - plot_h * i / 4
        svg += (f'<line x1="{pad_l}" x2="{w}" y1="{_num(y)}" y2="{_num(y)}" class="grid-line"/>'
                f'<text x="{pad_l - 6}" y="{_num(y + 4)}" class="axis" text-anchor="end">{fa(round(top * i / 4))}</text>')
    svg += (f'<path d="{area}" fill="{_e(color)}" opacity=".14"/>'
            f'<path d="{d}" fill="none" stroke="{_e(color)}" stroke-width="2.5" stroke-linejoin="round" stroke-linecap="round"/>')
    for i, (x, y) in enumerate(pts):
        svg += (f'<circle cx="{_num(x)}" cy="{_num(y)}" r="3.5" fill="{_e(color)}"><title>'
                f'{_e(labels[i] + ": " + fa(round(float(values[i]))) + unit)}</title></circle>')
        if n <= 8 or i % 2 == 0:
            svg += f'<text x="{_num(x)}" y="{height - 7}" class="axis" text-anchor="middle">{_e(labels[i])}</text>'
    return Markup(svg + "</svg>")
