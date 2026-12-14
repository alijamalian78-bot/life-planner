package planner

import (
	"net/url"
	"testing"
)

func coreStore(t *testing.T) *Store {
	db, _, err := OpenDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s := NewStore(db)
	s.IP = "1.2.3.4"
	return s
}

func regForm(u string) map[string]string {
	return map[string]string{"username": u, "email": u + "@x.com", "password": "Secret123x", "password2": "Secret123x"}
}

func TestCoreAccounts(t *testing.T) {
	s := coreStore(t)
	u, claimed, err := Register(s, regForm("alice"))
	if err != nil || u == nil || claimed {
		t.Fatal(err, claimed)
	}
	if _, _, err := Register(s, regForm("alice")); err == nil {
		t.Fatal("duplicate accepted")
	} else if _, ok := err.(*ConflictError); !ok {
		t.Fatalf("want conflict got %T", err)
	}
	if _, _, err := Register(s, map[string]string{"username": "b", "email": "x", "password": "1"}); err == nil {
		t.Fatal("invalid accepted")
	} else if _, ok := err.(*ValidationError); !ok {
		t.Fatalf("want validation got %T", err)
	}
	if got, err := AttemptLogin(s, "alice", "Secret123x"); err != nil || got.I("id") != u.I("id") {
		t.Fatal(err)
	}
	if _, err := AttemptLogin(s, "alice", "wrong"); err == nil {
		t.Fatal("wrong password accepted")
	}
	if _, err := AttemptLogin(s, "nobody", "whatever1"); err == nil {
		t.Fatal("unknown user accepted")
	}
	u = getUserRow(s, u.I("id"))
	av, err := ChangePassword(s, u, map[string]string{"current_password": "Secret123x", "new_password": "Other4567y", "new_password2": "Other4567y"})
	if err != nil || av != 2 {
		t.Fatal(av, err)
	}
	if _, err := AttemptLogin(s, "alice", "Other4567y"); err != nil {
		t.Fatal(err)
	}
}

func TestCoreSettings(t *testing.T) {
	s := coreStore(t)
	u, _, _ := Register(s, regForm("bob"))
	id := u.I("id")
	if AllSettings(s, id)["theme"] != "dark" {
		t.Fatal("default theme")
	}
	if err := SaveSettings(s, id, url.Values{"theme": {"light"}, "time_format": {"12"}, "notify_inapp": {"1"}, "default_remind": {"15"}, "timezone": {"Asia/Tehran"}}); err != nil {
		t.Fatal(err)
	}
	a := AllSettings(s, id)
	if a["theme"] != "light" || a["time_format"] != "12" || a["notify_inapp"] != "1" || a["notify_overdue"] != "0" || a["default_remind"] != "15" || a["timezone"] != "Asia/Tehran" {
		t.Fatal(a)
	}
	if err := SaveSettings(s, id, url.Values{"timezone": {"Mars/Base"}}); err == nil {
		t.Fatal("bad tz accepted")
	}
	EnsureDefaultCategories(s, id)
	if n := s.ValInt("SELECT COUNT(*) FROM categories WHERE user_id = ?", id); n != len(CategoryDefaults) {
		t.Fatal(n)
	}
}

func TestCorePbkdf2Compat(t *testing.T) {
	// hash produced by werkzeug generate_password_hash("secret", method="pbkdf2:sha256:1000", salt_length=8) semantic check via round trip
	h := HashPassword("pässword-1")
	if !CheckPassword(h, "pässword-1") || CheckPassword(h, "x") {
		t.Fatal("round trip")
	}
}

func TestCoreWerkzeugHash(t *testing.T) {
	h := "pbkdf2:sha256:260000$k4DWgFY7KWJH0eJZ$b8b815b22642108375c382f78404e4a33d39ee5af6ca98d6719093472261c407"
	if !CheckPassword(h, "hello123") || CheckPassword(h, "hello124") {
		t.Fatal("werkzeug compat")
	}
}
