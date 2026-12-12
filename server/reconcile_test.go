package main

import (
	"fmt"
	"testing"
	"time"
)

// العميل اللي في ndsctl من غير جلسة عندنا لازم يتقطع، واللي ليه جلسة يتحسب عادي.
func TestReconcileDropsOrphanAndChargesSession(t *testing.T) {
	s := testServer(t)
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	if _, err := s.store.LoginCard(codes[0], "AA:BB:CC:00:09:01", "10.0.9.1", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	clients := map[string]ndsClient{
		"AA:BB:CC:00:09:01": {MAC: "AA:BB:CC:00:09:01", State: "Authenticated", SessionSt: "0", Download: "1024", Upload: "0"},
		"AA:BB:CC:00:09:02": {MAC: "AA:BB:CC:00:09:02", State: "Authenticated", SessionSt: "0", Download: "1024", Upload: "0"},
	}
	var deauthed []string
	s.reconcile(clients, now, func(mac string) error {
		deauthed = append(deauthed, mac)
		return nil
	})
	if len(deauthed) != 1 || deauthed[0] != "AA:BB:CC:00:09:02" {
		t.Fatalf("القطع غلط: %v", deauthed)
	}
	c, _ := s.store.Card(codes[0])
	if c.UsedBytes != 1024*1024 {
		t.Fatalf("الاستهلاك مش محسوب: %d", c.UsedBytes)
	}
}

// عميل "Preauthenticated" (واقف في صفحة الدخول، لسه ما سجّلش كارت) مش يتيم
// ومفيش له جلسة أصلاً — متقطعوش ولا تحاول.
func TestReconcileIgnoresPreauthClient(t *testing.T) {
	s := testServer(t)
	now := time.Now().Unix()
	clients := map[string]ndsClient{
		"AA:BB:CC:00:09:09": {MAC: "AA:BB:CC:00:09:09", State: "Preauthenticated", SessionSt: "0", Download: "0", Upload: "0"},
	}
	var deauthed []string
	s.reconcile(clients, now, func(mac string) error {
		deauthed = append(deauthed, mac)
		return nil
	})
	if len(deauthed) != 0 {
		t.Fatalf("مفروض ميتقطعش عميل Preauthenticated: %v", deauthed)
	}
}

// ضمان المدة: لو openNDS مدّ الوقت (مسار × 60)، إحنا بنقفل عند حد الجلسة الحقيقي
func TestSessionLengthBackstop(t *testing.T) {
	s := testServer(t)
	p, err := s.store.UpsertProfile(Profile{Name: "نص ساعة", DownKbps: 2048, UpKbps: 512, SessionMin: 1, SharedUsers: 1})
	if err != nil {
		t.Fatal(err)
	}
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	sess, err := s.store.LoginCard(codes[0], "AA:BB:CC:00:09:03", "10.0.9.3", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	if sess.LimitSec != 60 {
		t.Fatalf("حد الجلسة مش 60 ثانية: %d", sess.LimitSec)
	}
	now := time.Now().Unix()
	var deauthed []string
	clients := map[string]ndsClient{
		"AA:BB:CC:00:09:03": {MAC: "AA:BB:CC:00:09:03", SessionSt: fmt.Sprint(now - 61), Download: "0", Upload: "0"},
	}
	s.reconcile(clients, now, func(mac string) error {
		deauthed = append(deauthed, mac)
		return nil
	})
	if len(deauthed) != 1 {
		t.Fatalf("مدة الجلسة مش متطبقة: %v", deauthed)
	}
}

// لو openNDS فاهم المدة دقايق، الجلسة بتطول 60 مرة (session_end بعيد جداً).
// الـ poll لازم يقفلها ويقطع الجهاز في حد الكارت الحقيقي، مش يستنى openNDS.
func TestPollCutsWhenOpenNDSSessionRunsLong(t *testing.T) {
	s := testServer(t)
	p, err := s.store.UpsertProfile(Profile{Name: "دقيقة", DownKbps: 2048, UpKbps: 512, SessionMin: 1, SharedUsers: 1})
	if err != nil {
		t.Fatal(err)
	}
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	now := time.Now().Unix()
	// الجلسة بدأت عندنا من 70 ثانية (حدها 60)
	sess, err := s.store.LoginCard(codes[0], "AA:BB:CC:00:0A:01", "10.0.10.1", now-70)
	if err != nil {
		t.Fatal(err)
	}
	if sess.LimitSec != 60 {
		t.Fatalf("حد الجلسة مش 60: %d", sess.LimitSec)
	}
	// openNDS شايف الجلسة لسه جديدة و session_end بعيد (يعني هو مش هيقطعها)
	farEnd := fmt.Sprint(now + 86400*30)
	clients := map[string]ndsClient{
		"AA:BB:CC:00:0A:01": {
			MAC:        "AA:BB:CC:00:0A:01",
			SessionSt:  fmt.Sprint(now), // بداية جديدة من ناحية openNDS
			SessionEnd: farEnd,          // نهاية بعيدة جداً
			Download:   "0",
			Upload:     "0",
		},
	}
	var deauthed []string
	s.reconcile(clients, now, func(mac string) error {
		deauthed = append(deauthed, mac)
		return nil
	})
	if len(deauthed) != 1 || deauthed[0] != "AA:BB:CC:00:0A:01" {
		t.Fatalf("الـ poll مرجّعش القطع: %v", deauthed)
	}
	if _, ok := s.store.SessionByMACAny("AA:BB:CC:00:0A:01"); ok {
		t.Fatal("الجلسة لسه شغالة بعد القطع")
	}
}

// كارت 24 ساعة: الرقم اللي بنبعته (86400) هو بالظبط 60 × 1440 — الافتراضي بتاع
// openNDS — فلازم يتعامل ثواني: عند 24 ساعة بالظبط يتقفل، وقبلها لسه شغال.
func TestDayCardSecondsNotMinutes(t *testing.T) {
	s := testServer(t)
	p, err := s.store.UpsertProfile(Profile{Name: "يوم", DownKbps: 4096, UpKbps: 1024, SessionMin: 1440, SharedUsers: 1})
	if err != nil {
		t.Fatal(err)
	}
	codes, _ := s.store.GenerateCards(p.ID, 1, "ب", "")
	start := time.Now().Unix()
	sess, err := s.store.LoginCard(codes[0], "AA:BB:CC:00:0B:01", "10.0.11.1", start)
	if err != nil {
		t.Fatal(err)
	}
	if sess.LimitSec != 86400 {
		t.Fatalf("حد الجلسة مش 86400 ثانية: %d", sess.LimitSec)
	}
	// نفس الرقم اللي بيروح لـ openNDS في الـ custom: 86400 ثانية زي ما هو
	wantLine(t, runBinAuth(t, encodeCustom(customField(sess, codes[0]))), "86400 1024 4096")

	clients := map[string]ndsClient{
		"AA:BB:CC:00:0B:01": {
			MAC:       "AA:BB:CC:00:0B:01",
			SessionSt: fmt.Sprint(start),
			Download:  "0",
			Upload:    "0",
		},
	}
	deauthed := 0
	s.reconcile(clients, start+23*3600, func(mac string) error { deauthed++; return nil })
	if deauthed != 0 {
		t.Fatalf("قطع الجلسة بدري بعد 23 ساعة: %d", deauthed)
	}
	s.reconcile(clients, start+86400, func(mac string) error { deauthed++; return nil })
	if deauthed != 1 {
		t.Fatalf("مقطعش عند 24 ساعة: %d", deauthed)
	}
	if _, ok := s.store.SessionByMACAny("AA:BB:CC:00:0B:01"); ok {
		t.Fatal("الجلسة لسه شغالة بعد 24 ساعة")
	}
}
