"""Unit tests (no server needed):  python tests/test_unit.py"""
import os
import sys
import tempfile
import unittest
from datetime import date, timedelta

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
os.environ["PLANNER_DATA_DIR"] = tempfile.mkdtemp()
os.environ["PLANNER_AUTOCREATE"] = "0"

import lib  # noqa: E402


class JalaliTests(unittest.TestCase):
    def test_known_dates(self):
        self.assertEqual(lib.g2j(2025, 3, 21), (1404, 1, 1))
        self.assertEqual(lib.j2g(1404, 1, 1), (2025, 3, 21))
        self.assertEqual(lib.g2j(2026, 11, 23), (1405, 9, 2))

    def test_round_trip_1990_2060(self):
        d = date(1990, 1, 1)
        while d < date(2060, 1, 1):
            self.assertEqual(lib.j2g(*lib.g2j(d.year, d.month, d.day)), (d.year, d.month, d.day))
            d += timedelta(days=1)

    def test_month_length(self):
        self.assertEqual([lib.month_length(1404, m) for m in (1, 6, 7, 11)], [31, 31, 30, 30])
        self.assertEqual(lib.month_length(1403, 12), 30)       # leap year
        self.assertEqual(lib.month_length(1404, 12), 29)

    def test_parse(self):
        self.assertEqual(lib.parse_jalali("۱۴۰۴/۰۱/۰۱"), "2025-03-21")
        self.assertEqual(lib.parse_jalali("1404-1-1"), "2025-03-21")
        self.assertIsNone(lib.parse_jalali(""))
        for bad in ("1404/13/01", "1404/07/31", "abc", "1404/1"):
            with self.assertRaises(ValueError):
                lib.parse_jalali(bad)


class FormatTests(unittest.TestCase):
    def test_digits_money_clock(self):
        self.assertEqual(lib.fa(1234), "۱۲۳۴")
        self.assertEqual(lib.money(1500000), "۱٬۵۰۰٬۰۰۰ تومان")
        self.assertEqual(lib.clock("14:30", "24"), "۱۴:۳۰")
        self.assertEqual(lib.clock("14:30", "12"), "۲:۳۰ ب.ظ")
        self.assertEqual(lib.duration(90), "۱ ساعت و ۳۰ دقیقه")

    def test_time_parse(self):
        self.assertEqual(lib.parse_time("9:05"), "09:05")
        self.assertEqual(lib.parse_time("۰۹:۳۰"), "09:30")
        self.assertIsNone(lib.parse_time(""))
        with self.assertRaises(ValueError):
            lib.parse_time("25:00")


class RepeatTests(unittest.TestCase):
    def test_simple(self):
        self.assertEqual(lib.next_occurrence("2026-01-01", "daily", 1), "2026-01-02")
        self.assertEqual(lib.next_occurrence("2026-01-01", "weekly", 2), "2026-01-15")
        self.assertEqual(lib.next_occurrence("2026-01-01", "interval", 10), "2026-01-11")
        self.assertIsNone(lib.next_occurrence("2026-01-01", "none", 1))

    def test_jalali_month_clamps(self):
        # 31 Shahrivar + 1 month -> 30 Mehr
        iso = lib.to_iso(1405, 6, 31)
        self.assertEqual(lib.from_iso(lib.next_occurrence(iso, "monthly", 1)), (1405, 7, 30))

    def test_weekdays(self):
        sat = "2026-11-21"                                      # a Saturday -> weekday 0
        self.assertEqual(lib.weekday(sat), 0)
        self.assertEqual(lib.next_occurrence(sat, "weekdays", 1, [2, 4]), "2026-11-23")   # Monday = 2
        self.assertIsNone(lib.next_occurrence(sat, "weekdays", 1, []))


class ScheduleTests(unittest.TestCase):
    def t(self, i, start, dur=None, day="2026-11-23", status="todo"):
        return {"id": i, "start_time": start, "duration_min": dur, "due_date": day, "status": status}

    def test_conflicts(self):
        pairs = lib.conflicts([self.t(1, "09:00", 60), self.t(2, "09:30", 30), self.t(3, "10:00", 30),
                               self.t(4, "09:10", 30, day="2026-11-24"), self.t(5, "09:00", 60, status="completed")])
        self.assertEqual({(a["id"], b["id"]) for a, b in pairs}, {(1, 2)})
        self.assertEqual(lib.conflict_ids(pairs), {1, 2})


class ChartTests(unittest.TestCase):
    def test_svg(self):
        self.assertIn("<svg", lib.chart_bars(["a", "b"], [{"name": "x", "values": [1, 5], "color": "#fff"}]))
        self.assertIn("داده‌ای", lib.chart_bars([], []))
        self.assertIn("<circle", lib.chart_donut([{"label": "a", "value": 3, "color": "#f00"}], "۳"))
        self.assertIn("<path", lib.chart_line(["a", "b", "c"], [1, 2, 3]))

    def test_labels_are_escaped(self):
        self.assertNotIn("<script>", lib.chart_bars(["<script>"], [{"name": "x", "values": [1], "color": "#fff"}]))


class DomainTests(unittest.TestCase):
    """Services against a real (temporary) SQLite file, inside a Flask app context."""

    @classmethod
    def setUpClass(cls):
        import db
        from app import create_app
        cls.app = create_app()
        cls.ctx = cls.app.test_request_context("/")
        cls.ctx.push()
        import core
        cls.core = core
        cls.user, _ = core.register({"username": "unit", "email": "u@x.co", "password": "Secret123x", "password2": "Secret123x"})
        cls.uid = cls.user["id"]
        core.ensure_default_categories(cls.uid)
        import domain
        cls.dm = domain

    @classmethod
    def tearDownClass(cls):
        cls.ctx.pop()

    def test_default_categories(self):
        self.assertEqual(len(self.dm.categories_list(self.uid)), 8)

    def test_isolation(self):
        other, _ = self.core.register({"username": "other", "email": "o@x.co", "password": "Secret123x", "password2": "Secret123x"})
        tid = self.dm.task_create(self.uid, {"title": "mine", "priority": "1"})
        with self.assertRaises(self.core.NotFound):
            self.dm.task_get(other["id"], tid)

    def test_recurring_creates_exactly_one_next(self):
        tid = self.dm.task_create(self.uid, {"title": "rep", "due": lib.jdate(lib.today()), "repeat_type": "daily", "repeat_every": "1"})
        self.dm.task_set_status(self.uid, tid, "completed")
        self.dm.task_set_status(self.uid, tid, "todo")
        self.dm.task_set_status(self.uid, tid, "completed")                  # must not duplicate
        series = self.dm.db.rows("SELECT due_date FROM tasks WHERE user_id = ? AND series_id = ?", (self.uid, tid))
        self.assertEqual(len(series), 2)
        self.assertEqual(len({r["due_date"] for r in series}), 2)

    def test_validation(self):
        with self.assertRaises(self.core.ValidationError):
            self.dm.task_create(self.uid, {"title": ""})
        with self.assertRaises(self.core.ValidationError):
            self.dm.task_create(self.uid, {"title": "x", "due": "1404/13/40"})
        with self.assertRaises(self.core.ValidationError):
            self.dm.task_create(self.uid, {"title": "x", "start": "1405/01/10", "due": "1405/01/05"})

    def test_finance_amounts(self):
        for bad in ("0", "-5", "abc", "", "−7"):
            with self.assertRaises(self.core.ValidationError, msg=bad):
                self.dm.fin_add_transaction(self.uid, {"type": "expense", "amount": bad})
        self.dm.fin_ensure_defaults(self.uid)
        self.dm.fin_add_transaction(self.uid, {"type": "income", "amount": "۱٬۲۰۰٬۰۰۰"})
        r = self.dm.fin_month(self.uid, self.dm.month_key(""), "", 1)
        self.assertEqual(r["income"], 1200000)

    def test_move_validates_date(self):
        tid = self.dm.task_create(self.uid, {"title": "mv"})
        with self.assertRaises(self.core.ValidationError):
            self.dm.task_move(self.uid, tid, "2026-02-31")
        self.dm.task_move(self.uid, tid, "2026-12-01")
        self.assertEqual(self.dm.task_get(self.uid, tid)["due_date"], "2026-12-01")

    def test_password_rules(self):
        self.assertIsNotNone(self.core._password_error("short1", "u", "e@x.co"))
        self.assertIsNotNone(self.core._password_error("onlyletters", "u", "e@x.co"))
        self.assertIsNotNone(self.core._password_error("password123", "u", "e@x.co"))
        self.assertIsNone(self.core._password_error("Secret123x", "u", "e@x.co"))

    def test_avatar_sniffing(self):
        import struct, zlib
        def chunk(t, d): return struct.pack(">I", len(d)) + t + d + struct.pack(">I", zlib.crc32(t + d) & 0xffffffff)
        png = b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", 32, 32, 8, 2, 0, 0, 0)) + chunk(b"IEND", b"")
        self.assertEqual(self.core._sniff_image(png), ("png", 32, 32))
        self.assertIsNone(self.core._sniff_image(b"<?php echo 1;"))
        self.assertIsNone(self.core._sniff_image(b"GIF89a" + b"0" * 40))


if __name__ == "__main__":
    unittest.main(verbosity=1)
