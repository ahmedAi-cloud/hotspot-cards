package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func portalFixture(t *testing.T) (*Server, *Card, *Profile, string) {
	t.Helper()
	srv := testServer(t)
	p, err := srv.store.UpsertProfile(Profile{
		Name: "باقة 10 جيجا", DownKbps: 4096, UpKbps: 2048,
		DataMB: 10240, ValidityDays: 30, SessionMin: 0, Price: 100,
	})
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	codes, err := srv.store.GenerateCards(p.ID, 1, "b1", "")
	if err != nil || len(codes) != 1 {
		t.Fatalf("cards: %v", err)
	}
	c, _ := srv.store.Card(codes[0])
	c.FirstUsed = time.Now().Unix() - 5*86400
	c.UsedBytes = 3 * 1024 * 1024 * 1024
	return srv, c, &p, codes[0]
}

func TestPortalPages(t *testing.T) {
	srv, c, p, code := portalFixture(t)
	st := srv.store.Settings()
	info := fasInfo{ClientIP: "192.168.1.50", ClientMAC: "AA:BB:CC:DD:EE:01"}

	login := srv.portalLogin(st, info, "tid123", "")
	for _, want := range []string{`action="/login"`, `name="code"`, `class="codeinput"`, `name="fas"`,
		`name="t" value="tid123"`, "الأسعار", `href='/prices'`} {
		if !strings.Contains(login, want) {
			t.Fatalf("صفحة الدخول ناقصة %q", want)
		}
	}
	if strings.Contains(login, "joinCode") || strings.Contains(login, "codeField") {
		t.Fatal("صفحة الدخول لسه محتاجة JavaScript — لازم تشتغل من غير JS")
	}
	if strings.Contains(login, "background:#fff") {
		t.Fatalf("صفحة الدخول لسه بالتصميم الفاتح القديم")
	}

	sess := &Session{Code: code, LimitSec: 0, LastSec: 0, LastBytes: c.UsedBytes}
	status := srv.portalStatus(st, info, sess, c, p, "الكارت شغال", "")
	for _, want := range []string{"المتبقي من الباقة", "المستهلك", "الأيام المتبقية", "25 يوم", "7.00 جيجا", `class="bar"`} {
		if !strings.Contains(status, want) {
			t.Fatalf("صفحة الحالة ناقصة %q", want)
		}
	}

	prices := srv.portalPrices(st)
	for _, want := range []string{"باقة 10 جيجا", "4 ميجا", "2 ميجا", "10 جيجا", "30 يوم", "100 جنيه"} {
		if !strings.Contains(prices, want) {
			t.Fatalf("صفحة الأسعار ناقصة %q", want)
		}
	}

	// تصميم مخصص بياخد مكان الافتراضي
	custom := `<!doctype html><html dir="rtl"><body><h1>{{net}}</h1>{{error}}` +
		`<form method="post" action="/login"><input name="fas" value="{{raw}}"><input name="t" value="{{tid}}">` +
		`<input name="code"></form><div>{{usage}}</div><i>{{ip}}</i></body></html>`
	st.PortalLogin = custom
	got := srv.portalLogin(st, info, "tid9", "كود غلط")
	if !strings.Contains(got, "كود غلط") || !strings.Contains(got, "tid9") || !strings.Contains(got, "192.168.1.50") {
		t.Fatalf("التصميم المخصص مش بياخد القيم: %s", got)
	}

	// تصميم ناقص حقول الدخول بيرجع للافتراضي بدل ما يقفل الدخول
	st.PortalLogin = `<html><body><h1>{{net}}</h1></body></html>`
	fallback := srv.portalLogin(st, info, "tid1", "")
	if !strings.Contains(fallback, `name="code"`) {
		t.Fatalf("التصميم المخصص الناقص لازم يرجع للافتراضي")
	}

	if os.Getenv("PORTAL_DUMP") != "" {
		dir := "/tmp/portal-preview"
		_ = os.MkdirAll(dir, 0o755)
		st.PortalLogin = ""
		_ = os.WriteFile(filepath.Join(dir, "login.html"), []byte(srv.portalLogin(st, info, "tid1", "")), 0o644)
		_ = os.WriteFile(filepath.Join(dir, "status.html"), []byte(status), 0o644)
		_ = os.WriteFile(filepath.Join(dir, "prices.html"), []byte(prices), 0o644)
	}
}

func TestPortalStatusRoute(t *testing.T) {
	srv, _, _, code := portalFixture(t)
	info := fasInfo{ClientIP: "192.168.1.50", ClientMAC: "AA:BB:CC:DD:EE:02"}
	if _, err := srv.store.LoginCard(code, info.ClientMAC, info.ClientIP, time.Now().Unix()); err != nil {
		t.Fatalf("login: %v", err)
	}
	mux := http.NewServeMux()
	srv.routesFAS(mux)
	q := "/status?fas=" + url.QueryEscape(fasBlob(info.ClientMAC, info.ClientIP, "h", "http://x/"))
	w := doGET(t, mux, q)
	if !strings.Contains(w, "حالة الاشتراك") || !strings.Contains(w, code) {
		t.Fatalf("صفحة الحالة مش بتعرض الكارت: %s", w)
	}
	// ممنوع ?code= من جهاز تاني: بيرجع صفحة الدخول من غير أي بيانات كارت
	other := fasInfo{ClientIP: "192.168.1.99", ClientMAC: "AA:BB:CC:DD:EE:99"}
	q2 := "/status?fas=" + url.QueryEscape(fasBlob(other.ClientMAC, other.ClientIP, "h", "http://x/")) + "&code=" + code
	leak := doGET(t, mux, q2)
	if strings.Contains(leak, code) || strings.Contains(leak, "المتبقي من الباقة") {
		t.Fatalf("صفحة الحالة بتكشف كارت جهاز تاني: %s", leak[:300])
	}
	if !strings.Contains(leak, `name="code"`) {
		t.Fatalf("الجهاز الغريب لازم يشوف صفحة الدخول")
	}

	w2 := doGET(t, mux, "/prices")
	if !strings.Contains(w2, "الباقات") {
		t.Fatalf("صفحة الأسعار مش شغالة")
	}
}

func doGET(t *testing.T, mux *http.ServeMux, path string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec.Body.String()
}

// ---------- QR على الكارت: الكود بيوصل من originurl ويتملا في الخانة ----------

func TestQRCodeFromURL(t *testing.T) {
	cases := map[string]string{
		"http://192.168.1.1/c/12345678":  "12345678",
		"http://192.168.1.1/c/abcd2345":  "ABCD2345",
		"http://192.168.1.1/c/12345678/": "12345678",
		"http://192.168.1.1/?c=99887766": "99887766",
		"http://192.168.1.1/":            "",
		"http://192.168.1.1/c/12-34":     "",
		"http://192.168.1.1/c/":          "",
		"javascript:alert(1)":            "",
		"":                               "",
		"http://192.168.1.1/c/123456789012345678901234567890": "",
	}
	for in, want := range cases {
		if got := qrCodeFromURL(in); got != want {
			t.Fatalf("%q -> %q، المفروض %q", in, got, want)
		}
	}
}

// الصفحة الافتراضية: الخانة جاهزة بالكود
func TestFASPrefillsCodeFromQR(t *testing.T) {
	s := testServer(t)
	blob := fasBlob("AA:BB:CC:00:00:21", "10.0.0.21", "hidQR", "http://192.168.1.1/c/12345678")
	req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
	rec := httptest.NewRecorder()
	s.handleFASGet(rec, req)
	page := rec.Body.String()
	if !strings.Contains(page, `name="code"`) || !strings.Contains(page, `value="12345678"`) {
		t.Fatalf("الكود مش متملي في الصفحة:\n%s", page[:min(len(page), 900)])
	}
	if ticketFromPage(page) == "" {
		t.Fatal("مفيش تذكرة في صفحة الـQR")
	}
}

// التصميم المخصص: سكربت بيملا الخانة (مش بنلمس HTML المستخدم)
func TestFASPrefillsCodeInCustomTemplate(t *testing.T) {
	s := testServer(t)
	st := s.store.Settings()
	st.PortalLogin = `<html><body><form method="post" action="/login"><input type="hidden" name="fas" value="{{raw}}"><input type="hidden" name="t" value="{{tid}}"><input type="text" name="code"></form></body></html>`
	if err := s.store.SetSettings(st); err != nil {
		t.Fatal(err)
	}
	blob := fasBlob("AA:BB:CC:00:00:22", "10.0.0.22", "hidQR2", "http://192.168.1.1/c/55667788")
	req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
	rec := httptest.NewRecorder()
	s.handleFASGet(rec, req)
	page := rec.Body.String()
	if !strings.Contains(page, `55667788`) || !strings.Contains(page, "querySelectorAll") {
		t.Fatalf("السكربت مش موجود في التصميم المخصص:\n%s", page)
	}
	if strings.Contains(page, "{{") {
		t.Fatalf("علامة مخصصة ماتستبدلتش:\n%s", page)
	}
}

// من غير QR: الصفحة زي ما هي (السلوك الافتراضي مااتغيّرش)
func TestFASNoPrefillWithoutQR(t *testing.T) {
	s := testServer(t)
	blob := fasBlob("AA:BB:CC:00:00:23", "10.0.0.23", "hidQR3", "http://example.com/page")
	req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
	rec := httptest.NewRecorder()
	s.handleFASGet(rec, req)
	page := rec.Body.String()
	if strings.Contains(page, `maxlength="20" value=`) {
		t.Fatalf("في قيمة متملية من غير QR:\n%s", page[:min(len(page), 900)])
	}
	if strings.Contains(page, "querySelectorAll") {
		t.Fatal("سكربت الـQR ظهر من غير QR")
	}
}
