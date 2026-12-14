package planner

import "testing"

func TestJalali(t *testing.T) {
	cases := map[string][3]int{"2026-11-24": {1405, 9, 3}, "2025-03-21": {1404, 1, 1}, "2026-03-21": {1405, 1, 1}, "2024-03-19": {1402, 12, 29}, "2025-03-20": {1403, 12, 30}}
	for iso, want := range cases {
		y, m, d := FromISO(iso)
		if [3]int{y, m, d} != want {
			t.Errorf("%s -> %d/%d/%d want %v", iso, y, m, d, want)
		}
		if got := ToISO(want[0], want[1], want[2]); got != iso {
			t.Errorf("back %v -> %s want %s", want, got, iso)
		}
	}
	if MonthLength(1403, 12) != 30 || MonthLength(1404, 12) != 29 {
		t.Error("leap")
	}
	if Fa(12) != "۱۲" || Money(1234567) != "۱٬۲۳۴٬۵۶۷ تومان" {
		t.Error(Money(1234567))
	}
	if AddJalaliMonths("2026-03-21", 1) != "2026-04-21" {
		t.Error(AddJalaliMonths("2026-03-21", 1))
	}
	if Weekday("2026-11-21") != 0 { // Saturday
		t.Error("weekday")
	}
}
