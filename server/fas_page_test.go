package main

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// الصفحات اللي بتطلع من غير فورم (429 / من غير blob / جهاز مش مطابق) كانت
// بتطلع %!s(MISSING) مكان اسم الشبكة، لأن fasHead كان format string وفيه %s
// للعنوان و%s تاني للحقل. الباج ده عاش من v1.0.19 لـv1.0.21.
func TestFASPlainPagesHaveNetworkName(t *testing.T) {
	s := testServer(t)
	name := s.store.Settings().NetName
	blob := fasBlob("AA:BB:CC:00:00:45", "10.0.0.45", "hidP", "http://x/")
	h := noStore(s.handleFASGet)

	check := func(label string, rec *httptest.ResponseRecorder) {
		t.Helper()
		page := rec.Body.String()
		if strings.Contains(page, "%!s") {
			t.Fatalf("%s: في %%!s(MISSING):\n%s", label, page[:min(len(page), 600)])
		}
		if !strings.Contains(page, "<title>"+name+"</title>") {
			t.Fatalf("%s: العنوان مش فيه اسم الشبكة:\n%s", label, page[:min(len(page), 500)])
		}
		if !strings.Contains(page, "<h1>"+name+"</h1>") {
			t.Fatalf("%s: الـh1 مش فيه اسم الشبكة:\n%s", label, page[:min(len(page), 500)])
		}
	}

	// 1) من غير blob
	req := httptest.NewRequest("GET", "/fas", nil)
	req.RemoteAddr = "10.0.0.45:5555"
	rec := httptest.NewRecorder()
	h(rec, req)
	check("من غير blob", rec)
	if !strings.Contains(rec.Body.String(), "location.reload()") {
		t.Fatal("صفحة «من غير blob» مفيهاش زرار جرّب تاني")
	}

	// 2) جهاز مش مطابق لجدول الجيران
	s.neigh = func(string) (string, error) { return "DE:AD:BE:EF:00:09", nil }
	req2 := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
	req2.RemoteAddr = "10.0.0.45:5555"
	rec2 := httptest.NewRecorder()
	h(rec2, req2)
	if rec2.Code != 403 {
		t.Fatalf("صفحة الحجب = %d، المفروض 403", rec2.Code)
	}
	check("صفحة الحجب", rec2)
	if !strings.Contains(rec2.Body.String(), "location.reload()") {
		t.Fatal("صفحة الحجب مفيهاش زرار جرّب تاني")
	}
}

// زيارة يدوية لعنوان /fas من غير أي fas= في الرابط (زي ما بيحصل لما حد يدوس
// زرار «رجوع للدخول» في صفحة الأسعار/الحالة، لأنه بيروح لـ/fas بدون البلوب):
// لازم يلاقي الجهاز عن طريق جدول الجيران ويرجّع صفحة الدخول الحقيقية، مش
// صفحة «افتح الصفحة من الشبكة» الميتة.
func TestFASGetWithoutBlob(t *testing.T) {
	s := testServer(t)
	const mac = "AA:BB:CC:DD:EE:60"
	const ip = "10.0.0.60"
	s.neigh = func(q string) (string, error) {
		if q == ip {
			return mac, nil
		}
		return "", nil
	}
	h := noStore(s.handleFASGet)

	req := httptest.NewRequest("GET", "/fas", nil)
	req.RemoteAddr = ip + ":5555"
	rec := httptest.NewRecorder()
	h(rec, req)
	body := rec.Body.String()
	if strings.Contains(body, "افتح الصفحة من الشبكة") {
		t.Fatalf("زيارة /fas من غير blob المفروض تلاقي الجهاز من جدول الجيران مش توقف: %s", body[:min(len(body), 400)])
	}
	if !strings.Contains(body, `name="code"`) {
		t.Fatalf("المفروض يرجع صفحة الدخول الحقيقية: %s", body[:min(len(body), 400)])
	}

	// بقى عنده جلسة شغالة: زيارة /fas اليدوية المفروض توريه استهلاكه
	// بدل ما تطلّعله فورم دخول وهو أصلاً متصل.
	p, err := s.store.UpsertProfile(Profile{Name: "باقة", DownKbps: 1024, UpKbps: 512, DataMB: 1000, ValidityDays: 30, Price: 10})
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	codes, err := s.store.GenerateCards(p.ID, 1, "b", "")
	if err != nil || len(codes) != 1 {
		t.Fatalf("cards: %v", err)
	}
	if _, err := s.store.LoginCard(codes[0], mac, ip, time.Now().Unix()); err != nil {
		t.Fatalf("login: %v", err)
	}
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("GET", "/fas", nil)
	req2.RemoteAddr = ip + ":5555"
	h(rec2, req2)
	body2 := rec2.Body.String()
	if strings.Contains(body2, `name="code"`) {
		t.Fatalf("جهاز متصل بيفتح /fas المفروض يشوف حالته مش فورم الدخول: %s", body2[:min(len(body2), 400)])
	}
	if !strings.Contains(body2, "المتبقي من الباقة") {
		t.Fatalf("صفحة الحالة مش فيها المتبقي من الباقة: %s", body2[:min(len(body2), 600)])
	}
	if strings.Contains(body2, "fas?login=1") {
		t.Fatalf("متصل والكارت فيه رصيد: المفروض مفيش زرار كارت جديد: %s", body2[:min(len(body2), 600)])
	}

	// ورابط login=1 (من صفحة الكارت الخلصان) لازم يرجّعه لفورم الدخول
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest("GET", "/fas?login=1", nil)
	req3.RemoteAddr = ip + ":5555"
	h(rec3, req3)
	body3 := rec3.Body.String()
	if !strings.Contains(body3, `name="code"`) {
		t.Fatalf("login=1 المفروض يوري فورم الدخول: %s", body3[:min(len(body3), 400)])
	}
}

// صفحة /status: استهلاك الجهاز نفسه، بتحدّث نفسها، ومفيش زرار كارت جديد طول ما الكارت فيه رصيد.
func TestFASStatusPageShowsUsageAndRefreshes(t *testing.T) {
	s := testServer(t)
	const mac = "AA:BB:CC:DD:EE:61"
	const ip = "10.0.0.61"
	s.neigh = func(q string) (string, error) {
		if q == ip {
			return mac, nil
		}
		return "", nil
	}
	p, err := s.store.UpsertProfile(Profile{Name: "باقة", DownKbps: 1024, UpKbps: 512, DataMB: 1000, ValidityDays: 30, Price: 10})
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	codes, err := s.store.GenerateCards(p.ID, 1, "b", "")
	if err != nil || len(codes) != 1 {
		t.Fatalf("cards: %v", err)
	}
	if _, err := s.store.LoginCard(codes[0], mac, ip, time.Now().Unix()); err != nil {
		t.Fatalf("login: %v", err)
	}
	req := httptest.NewRequest("GET", "/status", nil)
	req.RemoteAddr = ip + ":5555"
	rec := httptest.NewRecorder()
	noStore(s.handleFASStatus)(rec, req)
	body := rec.Body.String()
	for _, want := range []string{"المتبقي من الباقة", "المستهلك", "الأيام المتبقية", "location.reload()", "setTimeout"} {
		if !strings.Contains(body, want) {
			t.Fatalf("صفحة الحالة ناقصة %q: %s", want, body[:min(len(body), 800)])
		}
	}
	if strings.Contains(body, "fas?login=1") || strings.Contains(body, "كارت جديد") || strings.Contains(body, "بكارت تاني") {
		t.Fatalf("متصل والكارت فيه رصيد: المفروض مفيش زرار كارت جديد: %s", body[:min(len(body), 800)])
	}
}

// صفحة الدخول: لازم تعرّف العميل عنوان صفحة حالته وزرار «شوف استهلاكي».
func TestFASLoginPageLinksToStatus(t *testing.T) {
	s := testServer(t)
	const ip = "10.0.0.62"
	const mac = "AA:BB:CC:DD:EE:62"
	s.neigh = func(q string) (string, error) {
		if q == ip {
			return mac, nil
		}
		return "", nil
	}
	req := httptest.NewRequest("GET", "/fas", nil)
	req.RemoteAddr = ip + ":5555"
	req.Host = "192.168.50.1:2080"
	rec := httptest.NewRecorder()
	noStore(s.handleFASGet)(rec, req)
	body := rec.Body.String()
	if !strings.Contains(body, "شوف استهلاكي") {
		t.Fatalf("صفحة الدخول مش فيها زرار «شوف استهلاكي»: %s", body[:min(len(body), 800)])
	}
	if !strings.Contains(body, "http://192.168.50.1:2080/status") {
		t.Fatalf("صفحة الدخول مش فيها عنوان صفحة الحالة: %s", body[:min(len(body), 800)])
	}
}

// صفحة الـ429: نفس الاسم + زرار + refresh تلقائي (iOS مالوش زرار reload).
func TestFAS429Page(t *testing.T) {
	s := testServer(t)
	name := s.store.Settings().NetName
	blob := fasBlob("AA:BB:CC:00:00:47", "10.0.0.47", "hidQ", "http://x/")
	h := noStore(s.handleFASGet)
	var rec *httptest.ResponseRecorder
	for i := 0; i <= fasLimitMax; i++ {
		req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
		req.RemoteAddr = "10.0.0.47:5555"
		rec = httptest.NewRecorder()
		h(rec, req)
	}
	if rec.Code != 429 {
		t.Fatalf("الطلب الزايد = %d، المفروض 429", rec.Code)
	}
	page := rec.Body.String()
	if strings.Contains(page, "%!s") {
		t.Fatalf("في %%!s(MISSING):\n%s", page[:min(len(page), 600)])
	}
	if !strings.Contains(page, "<title>"+name+"</title>") || !strings.Contains(page, "<h1>"+name+"</h1>") {
		t.Fatalf("اسم الشبكة ناقص:\n%s", page[:min(len(page), 600)])
	}
	if !strings.Contains(page, "location.reload()") {
		t.Fatal("مفيش زرار جرّب تاني")
	}
	if !strings.Contains(page, `http-equiv="refresh"`) {
		t.Fatal("مفيش refresh تلقائي")
	}
}

// خريطة حد الصفحة مابتعديش السقف حتى لو 600 IP في نفس الدقيقة.
func TestFASLimitMapCapped(t *testing.T) {
	s := testServer(t)
	for i := 0; i < 600; i++ {
		s.fasRateLimited(fmt.Sprintf("10.1.%d.%d", i/250, i%250+1))
	}
	if n := len(s.fasHits); n > fasHitsMax {
		t.Fatalf("الخريطة وصلت %d، السقف %d", n, fasHitsMax)
	}
}
