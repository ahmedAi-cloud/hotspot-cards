package main

import (
	"strings"
	"testing"
	"time"
)

// الجهاز بيرجع بعد قفل/فتح الواي فاي: لازم نقفل جلسته القديمة في openNDS في
// اللحظة دي عشان أول طلب يعدي على البوابة. قبل كده كنا بنستنى نتأكد إنه «مش
// موجود» فالتليفون كان بيرجع قبل التأكيد والميزة ماتشتغلش.
func TestReturnedCutsStaleSession(t *testing.T) {
	s := testServer(t)
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	mac := "AA:BB:CC:00:03:01"
	sess, err := s.store.LoginCard(codes[0], mac, "10.0.3.11", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	s.noteAbsent(mac, time.Now().Add(-2*time.Second).UnixMilli())
	s.returned(mac)
	if calls := readCalls(t, s); !strings.Contains(calls, "deauth") {
		t.Fatalf("مفيش قطع بعد رجوع الجهاز: %q", calls)
	}
	if got, ok := s.store.ActiveSessionByMAC(mac); !ok || got.ReconnectAt == 0 {
		t.Fatal("الجلسة مش معلّمة كـreconnect — لازم تفضل مفتوحة بالرصيد")
	}
	s.pendingMu.Lock()
	_, pending := s.pending[mac]
	s.pendingMu.Unlock()
	if !pending {
		t.Fatal("الجهاز مش في قائمة إعادة التأكيد — الأجهزة اللي مالهاش متصفح هتفضل من غير نت")
	}
	_ = sess
}

// تنقّل بين 2.4 و5 جيجا بيدّي حذف وإضافة في أقل من ثانية: ممنوع قطع جهاز متصل.
func TestReturnedSkipsFastRoam(t *testing.T) {
	s := testServer(t)
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	mac := "AA:BB:CC:00:03:02"
	if _, err := s.store.LoginCard(codes[0], mac, "10.0.3.12", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	s.noteAbsent(mac, time.Now().UnixMilli()) // رجع في نفس اللحظة
	s.returned(mac)
	if calls := readCalls(t, s); strings.Contains(calls, "deauth") {
		t.Fatalf("قطع جهاز تنقّل بين ترددين: %q", calls)
	}
}

// جهاز خرج ولسه بره: بعد التأكيد بنقطعه (عشان لما يرجع يمر على البوابة).
func TestDepartedCutsWhenStillGone(t *testing.T) {
	old := reconnectConfirmDelay
	reconnectConfirmDelay = 0
	defer func() { reconnectConfirmDelay = old }()
	s := testServer(t)
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	mac := "AA:BB:CC:00:03:03"
	if _, err := s.store.LoginCard(codes[0], mac, "10.0.3.13", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	s.present = func(string) (bool, error) { return false, nil }
	s.departed(mac)
	if calls := readCalls(t, s); !strings.Contains(calls, "deauth") {
		t.Fatalf("مفيش قطع لجهاز خرج: %q", calls)
	}
}

// ولو رجع قبل التأكيد: مفيش قطع من المسار ده (returned هي اللي هتتعامل).
func TestDepartedSkipsWhenBack(t *testing.T) {
	old := reconnectConfirmDelay
	reconnectConfirmDelay = 0
	defer func() { reconnectConfirmDelay = old }()
	s := testServer(t)
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	mac := "AA:BB:CC:00:03:04"
	if _, err := s.store.LoginCard(codes[0], mac, "10.0.3.14", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	s.present = func(string) (bool, error) { return true, nil }
	s.departed(mac)
	if calls := readCalls(t, s); strings.Contains(calls, "deauth") {
		t.Fatalf("قطع جهاز موجود: %q", calls)
	}
}

// مقارنة قراءتين لجدول البريج: اللي خرج واللي رجع.
func TestDiffFDB(t *testing.T) {
	prev := map[string]bool{"AA:00:00:00:00:01": true, "AA:00:00:00:00:02": true}
	cur := map[string]bool{"AA:00:00:00:00:02": true, "AA:00:00:00:00:03": true}
	gone, back := diffFDB(prev, cur)
	if len(gone) != 1 || gone[0] != "AA:00:00:00:00:01" {
		t.Fatalf("الخارج غلط: %v", gone)
	}
	if len(back) != 1 || back[0] != "AA:00:00:00:00:03" {
		t.Fatalf("الراجع غلط: %v", back)
	}
}
