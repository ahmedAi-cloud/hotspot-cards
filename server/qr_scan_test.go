package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// الـQR المطبوع بيفتح /c/CODE على بورت البوابة مباشرة، من غير بلوب من openNDS:
// لازم يوصل لفورم بيبعت نفسه، والدخول بيه ينجح.
func TestQRScanOpensPortal(t *testing.T) {
	const mac, ip = "AA:BB:CC:00:14:01", "10.0.14.1"
	s := testServer(t)
	s.neigh = func(q string) (string, error) {
		if q == ip {
			return mac, nil
		}
		return "", nil
	}
	mux := http.NewServeMux()
	s.routesFAS(mux)
	get := func(u, from string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", u, nil)
		req.Host = "192.168.50.1:2080"
		req.RemoteAddr = from + ":5555"
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	code := normalizeCode(oneDeviceCard(t, s))

	loc := get("/c/"+code, ip).Header().Get("Location")
	if !strings.HasPrefix(loc, "/fas?fas=") {
		t.Fatalf("الـQR ماحوّلش للبوابة: %q", loc)
	}
	page := get(loc, ip).Body.String()
	if !strings.Contains(page, autoSubmitMark) || !strings.Contains(page, code) {
		t.Fatalf("مفيش إرسال تلقائي:\n%s", page[:min(len(page), 500)])
	}
	rec := postLogin(t, s, fasField(t, page), code, ticketFromPage(page), ip)
	if rec.Code >= 400 || !strings.Contains(rec.Body.String(), "انت متصل") {
		t.Fatalf("الدخول من الـQR فشل: %d", rec.Code)
	}
	if calls := readCalls(t, s); !strings.Contains(strings.ToLower(calls), "auth "+strings.ToLower(mac)) {
		t.Fatalf("مفيش توثيق في openNDS: %q", calls)
	}

	// متصل ومسح تاني: صفحة رصيده. ولو اتقفل لصفحة المتبقي: «كمل».
	if l := get("/c/"+code, ip).Header().Get("Location"); l != "/status" {
		t.Fatalf("متصل ومسح: %q", l)
	}
	sess, _ := s.store.ActiveSessionByMAC(mac)
	s.store.SetReconnect(sess.ID, time.Now().Unix())
	assertResumePage(t, get(get("/c/"+code, ip).Header().Get("Location"), ip).Body.String())

	// كود مش سليم أو جهاز مش معروف: صفحة الدخول العادية
	if l := get("/c/ab-cd", ip).Header().Get("Location"); l != "/fas" {
		t.Fatalf("كود غلط: %q", l)
	}
	if l := get("/c/"+code, "10.0.14.99").Header().Get("Location"); l != "/fas" {
		t.Fatalf("جهاز مش معروف: %q", l)
	}
}
