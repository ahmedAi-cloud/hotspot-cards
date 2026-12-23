package main

import (
	"encoding/base64"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	st, err := NewStore(filepath.Join(dir, "cards.db.json"))
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	stub := filepath.Join(dir, "ndsctl")
	script := "#!/bin/sh\necho \"$@\" >> " + filepath.Join(dir, "calls.log") + "\nexit 0\n"
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatalf("stub: %v", err)
	}
	neighRetryGap = 0 // الاختبارات مش محتاجة تستنى
	srv := &Server{store: st, nds: &NDS{Path: stub}, token: "t", version: "test", faskey: "k3y"}
	testCallsDir[srv] = dir
	return srv
}

func fasBlob(mac, ip, hid, origin string) string {
	raw := "clientip=" + ip + ", clientmac=" + mac + ", gatewayname=test, hid=" + hid +
		", gatewayaddress=192.168.1.1, authdir=/opennds_auth/, originurl=" + origin + ", clientif=br-lan"
	return base64.StdEncoding.EncodeToString([]byte(raw))
}

func ticketFromPage(page string) string {
	i := strings.Index(page, `name="t" value="`)
	if i < 0 {
		return ""
	}
	rest := page[i+len(`name="t" value="`):]
	return rest[:strings.Index(rest, `"`)]
}

// P0-1: POST من غير التذكرة اللي إصدارها GET مرفوض
func TestFASPostWithoutTicketRefused(t *testing.T) {
	s := testServer(t)
	blob := fasBlob("AA:BB:CC:00:00:01", "10.0.0.5", "hid1", "http://x/")
	body := url.Values{"fas": {blob}, "code": {"ABCD-EFGH"}}
	req := httptest.NewRequest("POST", "/login", strings.NewReader(body.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.RemoteAddr = "10.0.0.5:5555"
	rec := httptest.NewRecorder()
	s.handleFASLogin(rec, req)
	if rec.Code != 403 {
		t.Fatalf("متوقع 403 من غير تذكرة، طلع %d", rec.Code)
	}
}

// P0-1: POST من IP مختلف عن الـ IP في البلوب مرفوض
func TestFASPostFromOtherIPRefused(t *testing.T) {
	s := testServer(t)
	blob := fasBlob("AA:BB:CC:00:00:02", "10.0.0.9", "hid2", "http://x/")
	tid := s.issueTicket(parseFAS(blob))
	body := url.Values{"fas": {blob}, "code": {"ABCD-EFGH"}, "t": {tid}}
	req := httptest.NewRequest("POST", "/login", strings.NewReader(body.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.RemoteAddr = "203.0.113.7:4444"
	rec := httptest.NewRecorder()
	s.handleFASLogin(rec, req)
	if rec.Code != 403 {
		t.Fatalf("متوقع 403 من IP غريب، طلع %d", rec.Code)
	}
}

// P0-1: GET بيصدر تذكرة مربوطة بالجهاز، والـ POST الصح بيعدي
func TestFASTicketHappyPath(t *testing.T) {
	s := testServer(t)
	blob := fasBlob("AA:BB:CC:00:00:03", "10.0.0.11", "hid3", "http://x/")
	req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
	rec := httptest.NewRecorder()
	s.handleFASGet(rec, req)
	tid := ticketFromPage(rec.Body.String())
	if tid == "" {
		t.Fatal("الصفحة مفيهاش تذكرة")
	}
	p := s.store.Profiles()[0]
	codes, err := s.store.GenerateCards(p.ID, 1, "b", "")
	if err != nil {
		t.Fatal(err)
	}
	body := url.Values{"fas": {blob}, "code": {codes[0]}, "t": {tid}}
	req2 := httptest.NewRequest("POST", "/login", strings.NewReader(body.Encode()))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req2.RemoteAddr = "10.0.0.11:5555"
	rec2 := httptest.NewRecorder()
	s.handleFASLogin(rec2, req2)
	// بعد الدخول مابنعرضش صفحة نجاح ثابتة: بنحوّل على openNDS وهو بيرجّع
	// العميل على صفحة المتبقي (/status?ok=1).
	// تحويل HTTP مباشر لـ openNDS — مفيش صفحة «بنكمّل الاتصال» في النص.
	if rec2.Code != 302 {
		t.Fatalf("الدخول فشل: %d", rec2.Code)
	}
	page := rec2.Header().Get("Location")
	if strings.Contains(rec2.Body.String(), "كمّل التصفح") || strings.Contains(rec2.Body.String(), `http-equiv="refresh"`) {
		t.Fatalf("لسه فيه صفحة وسطانية:\n%s", rec2.Body.String())
	}
	if !strings.Contains(page, "/opennds_auth/?tok=") || !strings.Contains(page, "status%3Fok%3D1") {
		t.Fatalf("صفحة الدخول مش بتحوّل على صفحة المتبقي:\n%s", page[:min(len(page), 700)])
	}
}

// P0-2: إعادة تشغيل الخدمة مش بتعيد حساب الجلسة
func TestApplyUsageSurvivesRestart(t *testing.T) {
	s := testServer(t)
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	sess, err := s.store.LoginCard(codes[0], "AA:BB:CC:00:00:04", "10.0.0.12", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	s.store.ApplyUsage(sess.ID, 600, 100*1024*1024, time.Now().Unix())
	s.store.ApplyUsage(sess.ID, 600, 100*1024*1024, time.Now().Unix())
	s.store.ApplyUsage(sess.ID, 600, 100*1024*1024, time.Now().Unix())
	c, _ := s.store.Card(codes[0])
	if c.UsedSec != 600 {
		t.Fatalf("الوقت اتحسب %d ثانية بدل 600", c.UsedSec)
	}
	if c.UsedBytes != 100*1024*1024 {
		t.Fatalf("الداتا اتحسبت %d بدل 100MB", c.UsedBytes)
	}
}

// 4: الداتا بتتقسم على الأجهزة، ومفيش صفر لكارت لسه فيه داتا
func TestQuotaSplitAndNeverZero(t *testing.T) {
	s := testServer(t)
	p, _ := s.store.UpsertProfile(Profile{Name: "بيانات", DownKbps: 10240, UpKbps: 4096, DataMB: 100, SharedUsers: 2})
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	code := codes[0]
	s1, err := s.store.LoginCard(code, "AA:BB:CC:00:00:05", "10.0.0.13", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	full := int64(100 * 1024)
	if s1.QuotaUpKB != full || s1.QuotaDnKB != full {
		t.Fatalf("quota جهاز واحد متوقع %d طلع up=%d down=%d", full, s1.QuotaUpKB, s1.QuotaDnKB)
	}
	s2, err := s.store.LoginCard(code, "AA:BB:CC:00:00:06", "10.0.0.14", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	if s2.QuotaDnKB != full/2 {
		t.Fatalf("جهازين: متوقع %d طلع %d", full/2, s2.QuotaDnKB)
	}
	if s2.RateDown != p.DownKbps/2 {
		t.Fatalf("السرعة اتقسمت غلط: %d", s2.RateDown)
	}
	p2, _ := s.store.UpsertProfile(Profile{Name: "صغير", DownKbps: 4096, UpKbps: 2048, DataMB: 1})
	c2, _ := s.store.GenerateCards(p2.ID, 1, "b2", "")
	s.store.mu.Lock()
	s.store.db.Cards[normalizeCode(c2[0])].UsedBytes = 1024*1024 - 100
	s.store.mu.Unlock()
	s3, err := s.store.LoginCard(c2[0], "AA:BB:CC:00:00:07", "10.0.0.15", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	if s3.QuotaDnKB != 1 {
		t.Fatalf("الباقي أقل من كيلو: متوقع 1 طلع %d", s3.QuotaDnKB)
	}
}

// 5: عدّاد المحاولات بيعد الغلط بس
func TestRateLimiterCountsFailuresOnly(t *testing.T) {
	s := testServer(t)
	for i := 0; i < 20; i++ {
		if s.tooManyFailures("10.0.0.20") {
			t.Fatalf("اتقفل بعد %d محاولة ناجحة", i)
		}
	}
	for i := 0; i < 10; i++ {
		s.noteFailure("10.0.0.20")
	}
	if !s.tooManyFailures("10.0.0.20") {
		t.Fatal("مقفلش بعد 10 محاولات غلط")
	}
	s.clearFailures("10.0.0.20")
	if s.tooManyFailures("10.0.0.20") {
		t.Fatal("مفتحش بعد النجاح")
	}
}

// 6: تعطيل الكارت مش بيقفل الجلسة لو القطع فشل
func TestDisableKeepsSessionWhenDeauthFails(t *testing.T) {
	s := testServer(t)
	bad := filepath.Join(t.TempDir(), "ndsctl")
	os.WriteFile(bad, []byte("#!/bin/sh\nexit 1\n"), 0o755)
	s.nds = &NDS{Path: bad}
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	if _, err := s.store.LoginCard(codes[0], "AA:BB:CC:00:00:08", "10.0.0.16", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/cards/x/disable", strings.NewReader(""))
	req.SetPathValue("code", codes[0])
	rec := httptest.NewRecorder()
	s.handleCardDisable(true)(rec, req)
	if rec.Code == 200 {
		t.Fatal("رد بالنجاح والقطع فشل")
	}
	if len(s.store.SessionsFor(codes[0])) != 1 {
		t.Fatal("الجلسة اتقفلت والقطع فشل")
	}
}

// 7: حذف كارت عليه جلسة شغالة مرفوض
func TestDeleteActiveCardRefused(t *testing.T) {
	s := testServer(t)
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	if _, err := s.store.LoginCard(codes[0], "AA:BB:CC:00:00:09", "10.0.0.17", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	if err := s.store.DeleteCard(codes[0]); err == nil {
		t.Fatal("الكارت اتحذف وهو متصل")
	}
}

// 9: الأرقام العربية و O/I/L
func TestNormalizeCodeArabicAndLookalikes(t *testing.T) {
	cases := map[string]string{
		"abcd efgh": "ABCDEFGH",
		"O0I1L":     "00111",
		"١٢٣٤":      "1234",
		"abc-d٥٦":   "ABCD56",
	}
	for in, want := range cases {
		if got := normalizeCode(in); got != want {
			t.Fatalf("normalizeCode(%q)=%q متوقع %q", in, got, want)
		}
	}
}

// 10: javascript: في originurl ممنوع
func TestSafeRedirBlocksJavascript(t *testing.T) {
	if got := safeRedir("javascript:alert(1)"); strings.Contains(got, "javascript") {
		t.Fatalf("عدّى javascript: %s", got)
	}
	if got := safeRedir("http://example.com/x"); got != "http://example.com/x" {
		t.Fatalf("http اتمنع: %s", got)
	}
	if got := safeRedir("https://example.com/"); got != "https://example.com/" {
		t.Fatalf("https اتمنع: %s", got)
	}
}

// السرعة: أي رقم مسموح لحد 100 ميجا، وأكتر من كده مرفوض
func TestSpeedCap(t *testing.T) {
	s := testServer(t)
	for _, mb := range []int{5, 10, 15, 20, 50, 100} {
		if _, err := s.store.UpsertProfile(Profile{Name: "p", DownKbps: mb * 1024, UpKbps: mb * 1024, SharedUsers: 1}); err != nil {
			t.Fatalf("%d ميجا اترفض: %v", mb, err)
		}
	}
	if _, err := s.store.UpsertProfile(Profile{Name: "p", DownKbps: 101 * 1024, UpKbps: 1024, SharedUsers: 1}); err == nil {
		t.Fatal("101 ميجا عدّى")
	}
	for _, p := range s.store.Profiles() {
		if p.DownKbps > MaxClientKbps || p.UpKbps > MaxClientKbps {
			t.Fatalf("بروفايل فوق السقف: %s %d", p.Name, p.DownKbps)
		}
	}
}

// 12: faskey من إعدادات openNDS
func TestReadOpenNDSConfig(t *testing.T) {
	f := filepath.Join(t.TempDir(), "opennds")
	os.WriteFile(f, []byte("config opennds 'opennds'\n\toption faskey 'abc123'\n\toption fas_secure_enabled '1'\n"), 0o644)
	key, sec := readOpenNDSConfig(f)
	if key != "abc123" || sec != 1 {
		t.Fatalf("key=%q sec=%d", key, sec)
	}
}

// 13: التوكن مش بيتقبل من query string
func TestTokenNotAcceptedInQuery(t *testing.T) {
	s := testServer(t)
	req := httptest.NewRequest("GET", "/api/ping?token=t", nil)
	if s.authOK(req) {
		t.Fatal("التوكن عدّى من query string")
	}
	req2 := httptest.NewRequest("GET", "/api/ping", nil)
	req2.Header.Set("X-Token", "t")
	if !s.authOK(req2) {
		t.Fatal("التوكن في الهيدر اترفض")
	}
}

// 20: ملف قاعدة تالف بيرجع من .bak
func TestStoreRecoversFromBackup(t *testing.T) {
	db := filepath.Join(t.TempDir(), "cards.db.json")
	st, err := NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	p := st.Profiles()[0]
	if _, err := st.GenerateCards(p.ID, 2, "b", ""); err != nil {
		t.Fatal(err)
	}
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(db, []byte("{تالف"), 0o644)
	st2, err := NewStore(db)
	if err != nil {
		t.Fatalf("مش قادر يرجع من .bak: %v", err)
	}
	if !st2.recoveredFromBackup {
		t.Fatal("معملش recovery")
	}
	if len(st2.db.Cards) == 0 {
		t.Fatal("النسخة الاحتياطية فاضية")
	}
}

// 15: إعادة طبع الباتش من غير قائمة في الذاكرة
func TestCardsByBatch(t *testing.T) {
	s := testServer(t)
	p := s.store.Profiles()[0]
	s.store.GenerateCards(p.ID, 5, "batch-1", "")
	s.store.GenerateCards(p.ID, 3, "batch-2", "")
	req := httptest.NewRequest("GET", "/api/cards/batch/x", nil)
	req.SetPathValue("batch", "batch-1")
	rec := httptest.NewRecorder()
	s.handleCardsByBatch(rec, req)
	if rec.Code != 200 {
		t.Fatalf("كود %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"total":5`) {
		t.Fatalf("العدد غلط: %s", rec.Body.String()[:200])
	}
}

// مسار سجل نداءات ndsctl لكل سيرفر اختبار
var testCallsDir = map[*Server]string{}

func readCalls(t *testing.T, s *Server) string {
	t.Helper()
	dir, ok := testCallsDir[s]
	if !ok {
		t.Fatal("مفيش مسار سجل للاختبار")
	}
	b, err := os.ReadFile(filepath.Join(dir, "calls.log"))
	if err != nil {
		return ""
	}
	return string(b)
}
