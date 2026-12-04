package main

import (
	"encoding/base64"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

func withNeigh(s *Server, mac string) {
	s.neigh = func(ip string) (string, error) { return mac, nil }
}

// P0-1 (re-test): بلوب بيحط MAC جهاز تاني لازم يترفض من جدول الجيران
func TestFASForgedMACRefused(t *testing.T) {
	s := testServer(t)
	// الجهاز الحقيقي اللي واخد الـ IP ده MAC تاني خالص
	withNeigh(s, "DE:AD:BE:EF:00:01")
	blob := fasBlob("AA:11:22:33:44:55", "10.0.0.40", "hidX", "http://x/")

	// GET: مفيش تذكرة أصلاً
	req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
	rec := httptest.NewRecorder()
	s.handleFASGet(rec, req)
	if rec.Code != 403 {
		t.Fatalf("GET ببلوب مزوّر متوقع 403 طلع %d", rec.Code)
	}
	if ticketFromPage(rec.Body.String()) != "" {
		t.Fatal("إصدار تذكرة لجهاز مزوّر")
	}

	// POST بتذكرة صادرة قبل كده برضه يترفض
	tid := s.issueTicket(parseFAS(blob))
	body := url.Values{"fas": {blob}, "code": {"ABCD-EFGH"}, "t": {tid}}
	req2 := httptest.NewRequest("POST", "/login", strings.NewReader(body.Encode()))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req2.RemoteAddr = "10.0.0.40:5555"
	rec2 := httptest.NewRecorder()
	s.handleFASLogin(rec2, req2)
	if rec2.Code != 403 {
		t.Fatalf("POST ببلوب مزوّر متوقع 403 طلع %d", rec2.Code)
	}
}

// P0-1: لما جدول الجيران يطابق، الدخول بيعدي
func TestFASNeighborMatchAllows(t *testing.T) {
	s := testServer(t)
	withNeigh(s, "AA:BB:CC:00:00:50")
	blob := fasBlob("AA:BB:CC:00:00:50", "10.0.0.50", "hidOK", "http://x/")
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")

	req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
	rec := httptest.NewRecorder()
	s.handleFASGet(rec, req)
	tid := ticketFromPage(rec.Body.String())
	if tid == "" {
		t.Fatal("مفيش تذكرة للجهاز الصح")
	}
	body := url.Values{"fas": {blob}, "code": {codes[0]}, "t": {tid}}
	req2 := httptest.NewRequest("POST", "/login", strings.NewReader(body.Encode()))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req2.RemoteAddr = "10.0.0.50:5555"
	rec2 := httptest.NewRecorder()
	s.handleFASLogin(rec2, req2)
	if rec2.Code != 200 {
		t.Fatalf("جهاز مطابق اترفض: %d", rec2.Code)
	}
}

// P0-1: المسار الأساسي بيرجّع rhid لـ openNDS مع الحدود في custom
func TestLoginRedirectsToOpenNDSWithRhid(t *testing.T) {
	s := testServer(t)
	withNeigh(s, "AA:BB:CC:00:00:60")
	blob := fasBlob("AA:BB:CC:00:00:60", "10.0.0.60", "hidR", "http://example.com/a")
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")

	req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
	rec := httptest.NewRecorder()
	s.handleFASGet(rec, req)
	tid := ticketFromPage(rec.Body.String())
	body := url.Values{"fas": {blob}, "code": {codes[0]}, "t": {tid}}
	req2 := httptest.NewRequest("POST", "/login", strings.NewReader(body.Encode()))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req2.RemoteAddr = "10.0.0.60:5555"
	rec2 := httptest.NewRecorder()
	s.handleFASLogin(rec2, req2)
	page := rec2.Body.String()

	wantRhid := s.rhid("hidR")
	if wantRhid == "" {
		t.Fatal("rhid فاضي")
	}
	if !strings.Contains(page, "tok="+url.QueryEscape(wantRhid)) {
		t.Fatalf("الصفحة مفيهاش redirect بـ tok: %s", page[:300])
	}
	if !strings.Contains(page, "192.168.1.1/opennds_auth/?tok=") {
		t.Fatal("الredirect مش رايح على gatewayaddress+authdir")
	}
	// الـ custom بيتبعت base64url (زي أمثلة openNDS)، وبنفكها زي ما binauth.sh بيفكها
	m := regexp.MustCompile(`custom=([^"&\s>]+)`).FindStringSubmatch(page)
	if m == nil {
		t.Fatalf("مفيش custom في الصفحة: %s", page[:300])
	}
	raw := m[1]
	if un, uerr := url.QueryUnescape(raw); uerr == nil {
		raw = un
	}
	dec, derr := base64.RawURLEncoding.DecodeString(raw)
	if derr != nil {
		dec, derr = base64.URLEncoding.DecodeString(raw)
	}
	if derr != nil || !strings.HasPrefix(string(dec), "hc1|") {
		t.Fatalf("custom مش hc1: %q (%v)", string(dec), derr)
	}
	if n := len(strings.Split(string(dec), "|")); n != 7 {
		t.Fatalf("custom فيه %d حقول بدل 7: %q", n, string(dec))
	}
	// المسار الأساسي مش بينده ndsctl auth
	if calls := readCalls(t, s); strings.HasPrefix(strings.TrimSpace(calls), "auth ") {
		t.Fatalf("نداء ndsctl auth في مسار openNDS: %s", calls)
	}
}

// P0-1: البلوب من غير gatewayaddress بيستخدم ndsctl كاحتياطي
func TestLoginFallsBackToNdsctl(t *testing.T) {
	s := testServer(t)
	withNeigh(s, "AA:BB:CC:00:00:70")
	raw := "clientip=10.0.0.70, clientmac=AA:BB:CC:00:00:70, gatewayname=test, hid=hidF, originurl=http://x/"
	blob := base64.StdEncoding.EncodeToString([]byte(raw))
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")

	req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
	rec := httptest.NewRecorder()
	s.handleFASGet(rec, req)
	tid := ticketFromPage(rec.Body.String())
	body := url.Values{"fas": {blob}, "code": {codes[0]}, "t": {tid}}
	req2 := httptest.NewRequest("POST", "/login", strings.NewReader(body.Encode()))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req2.RemoteAddr = "10.0.0.70:5555"
	rec2 := httptest.NewRecorder()
	s.handleFASLogin(rec2, req2)
	if calls := readCalls(t, s); !strings.Contains(calls, "auth ") {
		t.Fatalf("مفيش ndsctl auth في مسار الاحتياطي: %s", calls)
	}
}

// 5: كارت خلص مش بيتحسب في حد المحاولات
func TestLimiterIgnoresNonGuessErrors(t *testing.T) {
	s := testServer(t)
	withNeigh(s, "AA:BB:CC:00:00:80")
	p, _ := s.store.UpsertProfile(Profile{Name: "صغير", DownKbps: 4096, UpKbps: 2048, DataMB: 1, SharedUsers: 1})
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	code := codes[0]
	// نستهلك الكارت
	s.store.mu.Lock()
	s.store.db.Cards[normalizeCode(code)].UsedBytes = 2 * 1024 * 1024
	s.store.mu.Unlock()

	blob := fasBlob("AA:BB:CC:00:00:80", "10.0.0.80", "hidL", "http://x/")
	for i := 0; i < 12; i++ {
		req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
		rec := httptest.NewRecorder()
		s.handleFASGet(rec, req)
		tid := ticketFromPage(rec.Body.String())
		body := url.Values{"fas": {blob}, "code": {code}, "t": {tid}}
		r2 := httptest.NewRequest("POST", "/login", strings.NewReader(body.Encode()))
		r2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r2.RemoteAddr = "10.0.0.80:5555"
		w2 := httptest.NewRecorder()
		s.handleFASLogin(w2, r2)
	}
	if s.tooManyFailures("10.0.0.80") {
		t.Fatal("كارت خلص قفل الـ IP")
	}
	// وكود غلط فعلاً لازم يتحسب
	for i := 0; i < 10; i++ {
		s.noteFailure("10.0.0.81")
	}
	if !s.tooManyFailures("10.0.0.81") {
		t.Fatal("الكود الغلط مش بيتحسب")
	}
}

// 6: كارت متوقف والقطع فشل — الجلسة بتتقفل لما القطع ينجح في poll
func TestDisabledCardDeauthRetried(t *testing.T) {
	s := testServer(t)
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	sess, err := s.store.LoginCard(codes[0], "AA:BB:CC:00:00:90", "10.0.0.90", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.SetCardDisabled(codes[0], true); err != nil {
		t.Fatal(err)
	}
	// poll واحد: الكارت متوقف، الجلسة شغالة، ndsctl بيرد بنجاح
	s.reapDisabled(time.Now().Unix())
	if len(s.store.SessionsFor(codes[0])) != 0 {
		t.Fatal("الجلسة مقفلتش بعد ما القطع نجح")
	}
	_ = sess
}

// 21: handleCardGet بيرجع كارت واحد مش مصفوفة
func TestCardGetReturnsObject(t *testing.T) {
	s := testServer(t)
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	req := httptest.NewRequest("GET", "/api/cards/x", nil)
	req.SetPathValue("code", codes[0])
	rec := httptest.NewRecorder()
	s.handleCardGet(rec, req)
	body := rec.Body.String()
	if !strings.Contains(body, `"card":{"code"`) {
		t.Fatalf("الكارت مش كائن واحد: %s", body[:200])
	}
}

// item: فشل الاستماع على عنوان مش موجود بيرجع على 127.0.0.1
func TestListenFallback(t *testing.T) {
	ln, addr, err := listenWithFallback("127.0.0.1:0")
	if err != nil || ln == nil {
		t.Fatalf("listen: %v", err)
	}
	ln.Close()
	if addr != "127.0.0.1:0" {
		t.Fatalf("addr غريب: %s", addr)
	}
	// عنوان غير قابل للاستخدام: 203.0.113.1 مش على الجهاز
	ln2, addr2, err2 := listenWithFallback("203.0.113.1:18099")
	if err2 != nil {
		t.Skipf("البيئة بترفض كمان البديل: %v", err2)
	}
	defer ln2.Close()
	if !strings.HasPrefix(addr2, "127.0.0.1:") {
		t.Fatalf("مفيش fallback: %s", addr2)
	}
}

// جهاز لسه داخل الشبكة: أول محاولة مش في جدول الجيران وبعدين بيظهر
func TestNeighborRetriesBeforeRefusing(t *testing.T) {
	s := testServer(t)
	calls := 0
	s.neigh = func(ip string) (string, error) {
		calls++
		if calls < 3 {
			return "", nil
		}
		return "AA:BB:CC:00:00:AA", nil
	}
	info := fasInfo{ClientIP: "10.0.1.5", ClientMAC: "AA:BB:CC:00:00:AA"}
	if err := s.checkNeighbor(info); err != nil {
		t.Fatalf("لازم ينجح بعد المحاولات: %v", err)
	}
	if calls != 3 {
		t.Fatalf("عدد المحاولات %d", calls)
	}
}

// P0-B: الـ custom بيشيل كل الحدود اللي openNDS محتاجها
func TestCustomCarriesAllLimits(t *testing.T) {
	sess := Session{RateUp: 2048, RateDown: 10240, QuotaUpKB: 1048576, QuotaDnKB: 1048576, LimitSec: 3600}
	got := customField(sess, "09109164")
	want := "hc1|09109164|2048|10240|1048576|1048576|3600" // مدة الجلسة بالثواني
	if got != want {
		t.Fatalf("custom=%q متوقع %q", got, want)
	}
}

// P0-C: الجلسة اللي لسه ظهرتش في ndsctl مبتتقفلش في أول دورة
func TestSessionNotClosedBeforeSeen(t *testing.T) {
	s := testServer(t)
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	sess, err := s.store.LoginCard(codes[0], "AA:BB:CC:00:01:00", "10.0.2.1", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	if s.store.MarkMissing(sess.ID, 3) {
		t.Fatal("اتقفلت في أول غياب قبل ما تتشاف")
	}
	if s.store.MarkMissing(sess.ID, 3) {
		t.Fatal("اتقفلت في تاني غياب")
	}
	s.store.MarkSeen(sess.ID)
	if !s.store.MarkMissing(sess.ID, 3) {
		t.Fatal("بعد ما اتشافت واختفت لازم تتقفل فورا")
	}
	codes2, _ := s.store.GenerateCards(p.ID, 1, "b2", "")
	sess2, err2 := s.store.LoginCard(codes2[0], "AA:BB:CC:00:01:01", "10.0.2.2", time.Now().Unix())
	if err2 != nil {
		t.Fatalf("جلسة تانية: %v", err2)
	}
	var closed bool
	for i := 0; i < 3; i++ {
		closed = s.store.MarkMissing(sess2.ID, 3)
	}
	if !closed {
		t.Fatal("جلسة عمرها ما ظهرت مفيهاش timeout")
	}
}

// P0-C: الاستهلاك في نافذة السباق مش بيضيع
func TestUsageKeptWhileUnseen(t *testing.T) {
	s := testServer(t)
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	sess, _ := s.store.LoginCard(codes[0], "AA:BB:CC:00:01:02", "10.0.2.3", time.Now().Unix())
	s.store.ApplyUsage(sess.ID, 300, 500*1024*1024, time.Now().Unix())
	s.store.MarkMissing(sess.ID, 3)
	c, _ := s.store.Card(codes[0])
	if c.UsedBytes != 500*1024*1024 {
		t.Fatalf("الاستهلاك ضاع: %d", c.UsedBytes)
	}
}
