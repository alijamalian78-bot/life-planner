package planner

import "sort"

const MaxPwBytes = 128

var SettingDefaults = map[string]string{"theme": "dark", "timezone": "", "time_format": "24", "notify_inapp": "1", "notify_overdue": "1",
	"notify_habits": "1", "notify_browser": "1", "default_remind": ""}

var CommonZones = []string{"Asia/Tehran", "Asia/Dubai", "Asia/Baghdad", "Asia/Kabul", "Asia/Tashkent", "Asia/Baku", "Asia/Karachi",
	"Asia/Kolkata", "Europe/Istanbul", "Europe/Moscow", "Europe/London", "Europe/Berlin", "Europe/Paris",
	"America/New_York", "America/Chicago", "America/Los_Angeles", "America/Toronto", "Australia/Sydney",
	"Asia/Tokyo", "UTC"}

// ReminderOpt is one "remind me N minutes before" choice.
type ReminderOpt struct {
	Minutes int
	Label   string
}

var Reminders = []ReminderOpt{{0, "همان لحظه"}, {5, "۵ دقیقه قبل"}, {15, "۱۵ دقیقه قبل"}, {30, "۳۰ دقیقه قبل"},
	{60, "۱ ساعت قبل"}, {120, "۲ ساعت قبل"}, {1440, "۱ روز قبل"}, {2880, "۲ روز قبل"}}

func ReminderLabel(minutes int) (string, bool) {
	for _, r := range Reminders {
		if r.Minutes == minutes {
			return r.Label, true
		}
	}
	return "", false
}

var ActivityLabels = map[string]string{
	"register": "ساخت حساب", "login": "ورود به حساب", "login_failed": "تلاش ناموفق برای ورود", "logout": "خروج از حساب",
	"profile_update": "ویرایش پروفایل", "password_change": "تغییر رمز عبور", "project_add": "ساخت پروژه",
	"project_delete": "حذف پروژه", "task_add": "افزودن کار", "task_done": "انجام کار", "task_undone": "بازگرداندن کار",
	"task_today": "برنامه‌ریزی کار برای امروز", "task_delete": "حذف کار", "task_edit": "ویرایش کار",
	"task_status": "تغییر وضعیت کار", "task_move": "جابه‌جایی کار", "category_add": "ساخت دسته‌بندی",
	"category_edit": "ویرایش دسته‌بندی", "category_delete": "حذف دسته‌بندی", "habit_add": "ساخت عادت",
	"habit_edit": "ویرایش عادت", "habit_delete": "حذف عادت", "habit_log": "ثبت انجام عادت", "tx_add": "ثبت تراکنش",
	"tx_delete": "حذف تراکنش", "assistant": "دستیار هوشمند", "settings": "تغییر تنظیمات", "avatar": "تغییر تصویر پروفایل",
}

func sortStrings(s []string) { sort.Strings(s) }
