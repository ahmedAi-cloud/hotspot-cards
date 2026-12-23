package main

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// fasGetPage: GET /fas بالبلوب من نفس الـIP.
func fasGetPage(t *testing.T, s *Server, blob, ip string) string {
	t.Helper()
	req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
	req.RemoteAddr = ip + ":5555"
	rec := httptest.NewRecorder()
	s.handleFASGet(rec, req)
	return rec.Body.String()
}

var ticketRe = regexp.MustCompile(`name="t" value="([^"]+)"`)

// pressKml: العميل بيضغط «كمل» — POST /resume بالتذكرة اللي في الصفحة.
func pressKml(t *testing.T, s *Server, blob, ip, page string) string {
	t.Helper()
	m := ticketRe.FindStringSubmatch(page)
	if m == nil {
		t.Fatalf("مفيش تذكرة في صفحة المتبقي:\n%s", page[:min(len(page), 500)])
	}
	body := url.Values{"fas": {blob}, "t": {m[1]}}
	req := httptest.NewRequest("POST", "/resume", strings.NewReader(body.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.RemoteAddr = ip + ":5555"
	rec := httptest.NewRecorder()
	s.handleFASResume(rec, req)
	if rec.Code == 302 {
		// التحويل لـ openNDS بيبقى HTTP مباشر من غير صفحة في النص
		return "REDIRECT " + rec.Header().Get("Location")
	}
	return rec.Body.String()
}

// assertResumePage: صفحة المتبقي بزر «كمل» ومفيش أي حاجة بتوصّل لوحدها.
func assertResumePage(t *testing.T, page string) {
	t.Helper()
	if !strings.Contains(page, `action="/resume"`) || !strings.Contains(page, ">كمل</button>") {
		t.Fatalf("مفيش زر «كمل»:\n%s", page[:min(len(page), 700)])
	}
	if strings.Contains(page, "status%3Fok%3D1") || strings.Contains(page, "opennds_auth") ||
		strings.Contains(page, `http-equiv="refresh"`) {
		t.Fatalf("الصفحة بتأكد لوحدها من غير ما العميل يضغط «كمل»:\n%s", page[:min(len(page), 700)])
	}
	if strings.Contains(page, "window.close") {
		t.Fatal("الصفحة بتقفل نفسها")
	}
}

// جهاز كان شغال على كارت لسه فيه رصيد وجلسة اتقفلت: صفحة المتبقي بزر «كمل»
// ومفيش جلسة جديدة لحد ما يضغط. بعد «كمل» بيرجع بالباقي من غير كود.
func TestFASResumesLastCardWithoutCode(t *testing.T) {
	s := testServer(t)
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	mac := "AA:BB:CC:00:05:01"
	sess, err := s.store.LoginCard(codes[0], mac, "10.0.5.11", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	// استهلك شوية وقفل الجلسة (زي ما بيحصل لما الجهاز يخرج)
	s.store.ApplyUsage(sess.ID, 120, 50*1024*1024, time.Now().Unix())
	s.store.CloseSession(sess.ID, time.Now().Unix())

	blob := fasBlob(mac, "10.0.5.11", "hidRe", "http://example.com/")
	page := fasGetPage(t, s, blob, "10.0.5.11")
	if strings.Contains(page, `name="code"`) {
		t.Fatalf("طلب الكود تاني بدل صفحة المتبقي:\n%s", page[:min(len(page), 500)])
	}
	assertResumePage(t, page)
	if _, ok := s.store.ActiveSessionByMAC(mac); ok {
		t.Fatal("اتفتحت جلسة جديدة قبل ما العميل يضغط «كمل»")
	}

	out := pressKml(t, s, blob, "10.0.5.11", page)
	if !strings.Contains(out, "status%3Fok%3D1") || !strings.Contains(out, "hc1") {
		t.Fatalf("«كمل» مارجّعش الجهاز على صفحة المتبقي:\n%s", out[:min(len(out), 700)])
	}
	if _, ok := s.store.ActiveSessionByMAC(mac); !ok {
		t.Fatal("مفيش جلسة جديدة اتفتحت بعد «كمل»")
	}
}

// الكارت خلص: مفيش «كمل»، صفحة صفر وزر إدخال كارت جديد.
func TestFASResumeRefusedWhenCardUsed(t *testing.T) {
	s := testServer(t)
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	mac := "AA:BB:CC:00:05:02"
	sess, err := s.store.LoginCard(codes[0], mac, "10.0.5.12", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	s.store.ApplyUsage(sess.ID, 60, int64(p.DataMB)*1024*1024, time.Now().Unix())
	s.store.CloseSession(sess.ID, time.Now().Unix())

	blob := fasBlob(mac, "10.0.5.12", "hidRu", "http://example.com/")
	page := fasGetPage(t, s, blob, "10.0.5.12")
	if strings.Contains(page, "status%3Fok%3D1") || strings.Contains(page, `action="/resume"`) {
		t.Fatalf("كارت خلص فيه «كمل» أو تأكيد:\n%s", page[:min(len(page), 500)])
	}
	if !strings.Contains(page, "الكارت خلص") || !strings.Contains(page, "إدخال كارت جديد") {
		t.Fatalf("صفحة الصفر مش مظبوطة:\n%s", page[:min(len(page), 700)])
	}
}

// الكارت خلص وهو على الصفحة (بعد ما ظهر «كمل»): الضغط بيقول «الكارت خلصان»
// ويوديه صفحة إدخال الكارت، من غير أي تأكيد.
func TestFASKmlWhenCardRanOut(t *testing.T) {
	s := testServer(t)
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	mac := "AA:BB:CC:00:05:04"
	sess, err := s.store.LoginCard(codes[0], mac, "10.0.5.14", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	blob := fasBlob(mac, "10.0.5.14", "hidRk", "http://example.com/")
	page := fasGetPage(t, s, blob, "10.0.5.14")
	assertResumePage(t, page)

	// الرصيد خلص وهو لسه على الصفحة
	s.store.ApplyUsage(sess.ID, 60, int64(p.DataMB)*1024*1024, time.Now().Unix())
	out := pressKml(t, s, blob, "10.0.5.14", page)
	if !strings.Contains(out, cardDoneMsg) || !strings.Contains(out, `name="code"`) {
		t.Fatalf("المفروض «الكارت خلصان» وصفحة إدخال الكارت:\n%s", out[:min(len(out), 700)])
	}
	if strings.Contains(out, "status%3Fok%3D1") || strings.Contains(out, "opennds_auth") {
		t.Fatalf("أكد كارت خلصان:\n%s", out[:min(len(out), 500)])
	}
}

// «كمل» بتذكرة جهاز تاني أو من IP تاني مرفوض.
func TestFASKmlNeedsOwnTicket(t *testing.T) {
	s := testServer(t)
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	mac := "AA:BB:CC:00:05:05"
	if _, err := s.store.LoginCard(codes[0], mac, "10.0.5.15", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	blob := fasBlob(mac, "10.0.5.15", "hidRt", "http://example.com/")
	page := fasGetPage(t, s, blob, "10.0.5.15")
	// من IP تاني
	m := ticketRe.FindStringSubmatch(page)
	body := url.Values{"fas": {blob}, "t": {m[1]}}
	req := httptest.NewRequest("POST", "/resume", strings.NewReader(body.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.RemoteAddr = "10.0.5.99:5555"
	rec := httptest.NewRecorder()
	s.handleFASResume(rec, req)
	if rec.Code != 403 {
		t.Fatalf("المفروض 403 من IP تاني، جه %d", rec.Code)
	}
	// تذكرة مزوّرة: نفس صفحة المتبقي بزر جديد، مفيش تأكيد
	body = url.Values{"fas": {blob}, "t": {"fake"}}
	req = httptest.NewRequest("POST", "/resume", strings.NewReader(body.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.RemoteAddr = "10.0.5.15:5555"
	rec = httptest.NewRecorder()
	s.handleFASResume(rec, req)
	assertResumePage(t, rec.Body.String())
}

// الكارت مفتوح على جهاز تاني (عدد الأجهزة = 1): «كمل» بيرجّع صفحة الدخول
// بالسبب، ومفيش تأكيد.
func TestFASResumeRefusedWhenCardOnAnotherDevice(t *testing.T) {
	s := testServer(t)
	p := s.store.Profiles()[0]
	// بروفايل بجهاز واحد
	p.SharedUsers = 1
	p.ID = "p1"
	if _, err := s.store.UpsertProfile(p); err != nil {
		t.Fatal(err)
	}
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	// جهاز كان شغال على الكارت وبعدين خرج (جلسة مقفولة)
	mac := "AA:BB:CC:00:05:03"
	oldSess, err := s.store.LoginCard(codes[0], mac, "10.0.5.13", time.Now().Unix()-600)
	if err != nil {
		t.Fatal(err)
	}
	s.store.CloseSession(oldSess.ID, time.Now().Unix()-300)
	// وجهاز تاني شغال على نفس الكارت دلوقتي
	if _, err := s.store.LoginCard(codes[0], "AA:BB:CC:00:05:09", "10.0.5.19", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}

	blob := fasBlob(mac, "10.0.5.13", "hidRo", "http://example.com/")
	page := fasGetPage(t, s, blob, "10.0.5.13")
	assertResumePage(t, page)
	out := pressKml(t, s, blob, "10.0.5.13", page)
	if strings.Contains(out, "status%3Fok%3D1") {
		t.Fatalf("رجّع كارت مشغول على جهاز تاني:\n%s", out[:min(len(out), 500)])
	}
	if !strings.Contains(out, "جهاز تاني") {
		t.Fatalf("مفيش رسالة إن الكارت على جهاز تاني:\n%s", out[:min(len(out), 700)])
	}
}

// reconnect: الجهاز اللي فتح صفحة المتبقي بنفسه مستني «كمل» — reauthPending
// مايأكدهوش لوحده بعد 25 ثانية. الجهاز اللي مافتحش الصفحة (تلفزيون) بيتأكد.
func TestReauthPendingWaitsForKml(t *testing.T) {
	s := testServer(t)
	dir := t.TempDir()
	logPath := filepath.Join(dir, "calls.log")
	stub := filepath.Join(dir, "ndsctl")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\necho \"$@\" >> "+logPath+"\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	s.nds = &NDS{Path: stub}
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 2, "b", "")
	phone, tv := "AA:BB:CC:00:06:01", "AA:BB:CC:00:06:02"
	for i, mac := range []string{phone, tv} {
		if _, err := s.store.LoginCard(codes[i], mac, fmt.Sprintf("10.0.6.%d", 11+i), time.Now().Unix()); err != nil {
			t.Fatal(err)
		}
	}
	cut := time.Now().Unix() - 60 // اتقطعوا من دقيقة (أكتر من reconnectSilentAfter)
	s.pending = map[string]int64{phone: cut, tv: cut}
	// التليفون فتح صفحة المتبقي
	page := fasGetPage(t, s, fasBlob(phone, "10.0.6.11", "hidP", "http://example.com/"), "10.0.6.11")
	assertResumePage(t, page)

	clients := map[string]ndsClient{
		strings.ToLower(phone): {MAC: strings.ToLower(phone), State: "Preauthenticated"},
		strings.ToLower(tv):    {MAC: strings.ToLower(tv), State: "Preauthenticated"},
	}
	s.reauthPending(time.Now().Unix(), clients)
	b, _ := os.ReadFile(logPath)
	calls := string(b)
	if strings.Contains(calls, "auth "+strings.ToLower(phone)) {
		t.Fatalf("أكد التليفون لوحده وهو على صفحة «كمل»:\n%s", calls)
	}
	if !strings.Contains(calls, "auth "+strings.ToLower(tv)) {
		t.Fatalf("الجهاز اللي من غير متصفح مااتأكدش:\n%s", calls)
	}
}
