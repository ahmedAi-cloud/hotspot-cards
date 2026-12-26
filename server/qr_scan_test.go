package main

import (
	"context"
	"net"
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
	const base = "http://192.168.50.1:2080"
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
	if !strings.HasPrefix(loc, base+"/fas?fas=") {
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
	if l := get("/c/"+code, ip).Header().Get("Location"); l != base+"/status" {
		t.Fatalf("متصل ومسح: %q", l)
	}
	sess, _ := s.store.ActiveSessionByMAC(mac)
	s.store.SetReconnect(sess.ID, time.Now().Unix())
	assertResumePage(t, get(get("/c/"+code, ip).Header().Get("Location"), ip).Body.String())

	// كود مش سليم أو جهاز مش معروف: صفحة الدخول العادية
	if l := get("/c/ab-cd", ip).Header().Get("Location"); l != base+"/fas" {
		t.Fatalf("كود غلط: %q", l)
	}
	if l := get("/c/"+code, "10.0.14.99").Header().Get("Location"); l != base+"/fas" {
		t.Fatalf("جهاز مش معروف: %q", l)
	}
}

// الكروت القديمة: الـQR من غير بورت. التحويل لازم يبقى لبورت البوابة.
func TestQRScanOldLinkGoesToPortalPort(t *testing.T) {
	s := testServer(t)
	s.neigh = func(string) (string, error) { return "AA:BB:CC:00:14:02", nil }
	addr := &net.TCPAddr{IP: net.IPv4(192, 168, 50, 1), Port: 2080}
	req := httptest.NewRequest("GET", "/c/12345678", nil)
	req = req.WithContext(context.WithValue(req.Context(), http.LocalAddrContextKey, net.Addr(addr)))
	req.Host = "192.168.50.1"
	req.RemoteAddr = "10.0.14.2:5555"
	rec := httptest.NewRecorder()
	s.handleQRScan(rec, req)
	if l := rec.Header().Get("Location"); !strings.HasPrefix(l, "http://192.168.50.1:2080/fas?fas=") {
		t.Fatalf("فضل على بورت 80: %q", l)
	}
}

// جهاز كان على كارت واتمسح من عندنا: فتح الصفحة و«كمل» بيوصلوا لفورم الدخول
// (كانوا بيوقّعوا الصفحة ويطلع للعميل بيضا).
func TestDeletedCardShowsLoginForm(t *testing.T) {
	const mac, ip = "AA:BB:CC:00:14:03", "10.0.14.3"
	s := testServer(t)
	code := oneDeviceCard(t, s)
	sess := mustLogin(t, s, code, mac, ip, time.Now().Unix())
	s.store.CloseSession(sess.ID, time.Now().Unix())
	plain := fasBlob(mac, ip, "hidD", "http://example.com/")
	before := fasGetPage(t, s, plain, ip)
	assertResumePage(t, before)
	if err := s.store.DeleteCard(code); err != nil {
		t.Fatal(err)
	}
	if out := pressKml(t, s, plain, ip, before); !strings.Contains(out, `name="code"`) {
		t.Fatal("«كمل» على كارت ممسوح مش بيوري فورم الدخول")
	}
	page := fasGetPage(t, s, fasBlob(mac, ip, "hidD", "http://192.168.50.1:2080/c/12345678"), ip)
	if !strings.Contains(page, `name="code"`) || !strings.Contains(page, autoSubmitMark) {
		t.Fatal("QR كارت جديد بعد كارت ممسوح مابيتبعتش")
	}
}
