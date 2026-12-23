package main

import (
	"fmt"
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
	status := srv.portalStatus(st, info, sess, c, p, "الكارت شغال", toneOK, "")
	for _, want := range []string{"المتبقي من الباقة", "المستهلك", "الأيام المتبقية", "25 يوم", "7.00 جيجا", `class="bar"`} {
		if !strings.Contains(status, want) {
			t.Fatalf("صفحة الحالة ناقصة %q", want)
		}
	}

	// صفحة الأسعار بتعرض المدة والحجم والسعر بس — بدون اسم الباقة ولا السرعة
	prices := srv.portalPrices(st, fasInfo{})
	for _, want := range []string{"10 جيجا", "30 يوم", "100 جنيه", `class="badge"`, `class="price-cell"`} {
		if !strings.Contains(prices, want) {
			t.Fatalf("صفحة الأسعار ناقصة %q", want)
		}
	}
	if strings.Contains(prices, "باقة 10 جيجا") || strings.Contains(prices, "4 ميجا") {
		t.Fatalf("صفحة الأسعار لازم تبقى من غير اسم الباقة والسرعة: %s", prices)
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

// صفحة الأسعار مع تصميم مخصص فيه {{#rows}}..{{/rows}} — لازم يتحكم في أعمدة
// الجدول بنفسه من غير ما يحتاج تحديث للبرنامج (زي ملف بوابة MikroTik).
func TestPortalPricesCustomRowTemplate(t *testing.T) {
	srv, _, _, _ := portalFixture(t)
	st := srv.store.Settings()
	st.PortalPrices = `<html><body><table>` +
		`{{#rows}}<tr><td>{{name}}</td><td>{{speed}}</td><td>{{days}}</td></tr>{{/rows}}` +
		`</table>{{wa}}</body></html>`

	out := srv.portalPrices(st, fasInfo{})
	for _, want := range []string{"باقة 10 جيجا", "4 ميجا", "30 يوم"} {
		if !strings.Contains(out, want) {
			t.Fatalf("التصميم المخصص بـ{{#rows}} ناقص %q: %s", want, out)
		}
	}
	if strings.Contains(out, "{{#rows}}") || strings.Contains(out, "{{/rows}}") || strings.Contains(out, "{{name}}") {
		t.Fatalf("علامات {{#rows}} لازم تتشال بعد الاستبدال: %s", out)
	}

	// تصميم مخصص قديم من غير {{#rows}} لازم يفضل شغال بصف السيرفر الجاهز
	st.PortalPrices = `<html><body><table>{{rows}}</table></body></html>`
	old := srv.portalPrices(st, fasInfo{})
	if !strings.Contains(old, "30 يوم") {
		t.Fatalf("التصميم القديم من غير {{#rows}} المفروض يشتغل بصف السيرفر: %s", old)
	}

	// النسخة الافتراضية القابلة للنسخ لازم تحتوي على {{#rows}} وتتبدل صح لما تتحفظ
	starter := pricesStarterTemplate()
	if !strings.Contains(starter, "{{#rows}}") || !strings.Contains(starter, "{{/rows}}") {
		t.Fatalf("pricesStarterTemplate لازم يحتوي على {{#rows}}..{{/rows}}: %s", starter)
	}
	st.PortalPrices = starter
	rendered := srv.portalPrices(st, fasInfo{})
	if !strings.Contains(rendered, "30 يوم") || strings.Contains(rendered, "{{#rows}}") {
		t.Fatalf("النسخة الافتراضية المنسوخة لازم تترندر صح: %s", rendered)
	}
}

// حجم الباقة في صفحة الأسعار لازم يبقى لأقرب رقم صحيح بالجيجا — 2000 ميجا
// المفروض تظهر "2 جيجا" مش "1.95 جيجا"، عشان الرقم يبقى اللي البايع قصده.
func TestPortalPricesRoundsGB(t *testing.T) {
	srv := testServer(t)
	for _, mb := range []int{1000, 2000, 10000, 20000} {
		if _, err := srv.store.UpsertProfile(Profile{
			Name: fmt.Sprintf("باقة %d", mb), DownKbps: 1024, UpKbps: 512, DataMB: mb, ValidityDays: 1, Price: 5,
		}); err != nil {
			t.Fatalf("profile %d: %v", mb, err)
		}
	}
	out := srv.portalPrices(srv.store.Settings(), fasInfo{})
	for _, want := range []string{"1000 ميجا", "2 جيجا", "10 جيجا", "20 جيجا"} {
		if !strings.Contains(out, want) {
			t.Fatalf("صفحة الأسعار ناقصة %q (المفروض تقريب لأقرب جيجا): %s", want, out)
		}
	}
	if strings.Contains(out, "1.95 جيجا") || strings.Contains(out, "9.77 جيجا") || strings.Contains(out, "19.53 جيجا") {
		t.Fatalf("صفحة الأسعار لازم تقرّب الجيجا مش تفضل بكسور: %s", out)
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

// زيارة يدوية لعنوان /status من غير أي fas= في الرابط (يعني مفيش تحويل من
// openNDS): لازم يلاقي الجهاز بس عن طريق جدول الجيران (IP الطلب الحقيقي نفسه)
// ويعرض حالة الكارت على طول — العنوان ده المفروض يبقى سهل يتحفظ ويتكتب في أي وقت.
func TestPortalStatusWithoutBlob(t *testing.T) {
	srv, _, _, code := portalFixture(t)
	const mac = "AA:BB:CC:DD:EE:50"
	const ip = "10.0.0.50"
	srv.neigh = func(q string) (string, error) {
		if q == ip {
			return mac, nil
		}
		return "", nil
	}
	if _, err := srv.store.LoginCard(code, mac, ip, time.Now().Unix()); err != nil {
		t.Fatalf("login: %v", err)
	}
	mux := http.NewServeMux()
	srv.routesFAS(mux)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/status", nil)
	req.RemoteAddr = ip + ":5555"
	mux.ServeHTTP(rec, req)
	body := rec.Body.String()
	if !strings.Contains(body, "حالة الاشتراك") || !strings.Contains(body, code) {
		t.Fatalf("العنوان من غير blob لازم يعرض حالة الكارت: %s", body[:min(len(body), 400)])
	}

	// جهاز تاني (مش في جدول الجيران بالـmac ده): يرجع صفحة الدخول من غير أي بيانات كارت
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("GET", "/status", nil)
	req2.RemoteAddr = "10.0.0.51:5555"
	mux.ServeHTTP(rec2, req2)
	body2 := rec2.Body.String()
	if strings.Contains(body2, code) || !strings.Contains(body2, `name="code"`) {
		t.Fatalf("جهاز غير متصل لازم يشوف صفحة الدخول بس: %s", body2[:min(len(body2), 400)])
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

// ---------- P3 من مراجعة v1.0.20 ----------

// صفحات البوابة فيها الكود والـblob: ممنوع أي كاش.
func TestFASNoStoreHeaders(t *testing.T) {
	s := testServer(t)
	blob := fasBlob("AA:BB:CC:00:00:31", "10.0.0.31", "hidC", "http://x/")
	req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
	req.RemoteAddr = "10.0.0.31:5555"
	rec := httptest.NewRecorder()
	noStore(s.handleFASGet)(rec, req)
	cc := rec.Header().Get("Cache-Control")
	if !strings.Contains(cc, "no-store") {
		t.Fatalf("Cache-Control = %q، المفروض no-store", cc)
	}
	if rec.Header().Get("Pragma") != "no-cache" {
		t.Fatalf("Pragma = %q", rec.Header().Get("Pragma"))
	}
}

// الفلود على /fas: بعد 30 طلب من نفس الـIP بياخد 429، وكل طلب كان بيعمل تذكرة.
func TestFASRateLimitPerIP(t *testing.T) {
	s := testServer(t)
	blob := fasBlob("AA:BB:CC:00:00:32", "10.0.0.32", "hidD", "http://x/")
	h := noStore(s.handleFASGet)
	code := 0
	for i := 0; i < fasLimitMax+3; i++ {
		req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
		req.RemoteAddr = "10.0.0.32:5555"
		rec := httptest.NewRecorder()
		h(rec, req)
		code = rec.Code
		if i < fasLimitMax && rec.Code != 200 {
			t.Fatalf("طلب %d = %d قبل الحد", i, rec.Code)
		}
	}
	if code != 429 {
		t.Fatalf("بعد الحد = %d، المفروض 429", code)
	}
	// IP تاني مايتأثرش
	req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
	req.RemoteAddr = "10.0.0.33:5555"
	rec := httptest.NewRecorder()
	h(rec, req)
	if rec.Code != 200 {
		t.Fatalf("IP تاني = %d، المفروض 200", rec.Code)
	}
	// والراوتر نفسه (loopback) ممنوع يتحد
	for i := 0; i < fasLimitMax+5; i++ {
		req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
		req.RemoteAddr = "127.0.0.1:5555"
		rec := httptest.NewRecorder()
		h(rec, req)
		if rec.Code != 200 {
			t.Fatalf("loopback طلب %d = %d", i, rec.Code)
		}
	}
}

// الـQR: الكود بيتملا في الخانة، والعنوان بيتساب زي ما هو (قرار: مسح الـquery
// كان بيخلي refresh قبل الدخول يرجّع صفحة ميتة).
func TestQRPrefillKeepsURL(t *testing.T) {
	s := testServer(t)
	blob := fasBlob("AA:BB:CC:00:00:34", "10.0.0.34", "hidE", "http://192.168.1.1/c/12345678")
	req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
	req.RemoteAddr = "10.0.0.34:5555"
	rec := httptest.NewRecorder()
	s.handleFASGet(rec, req)
	page := rec.Body.String()
	if !strings.Contains(page, `value="12345678"`) {
		t.Fatalf("الكود مش متملي:\n%s", page[:min(len(page), 900)])
	}
	if strings.Contains(page, "replaceState") {
		t.Fatal("الصفحة بتمسح العنوان — القرار إننا مانعملهاش")
	}
	// من غير QR: مفيش قيمة ومفيش سكربت (السلوك الافتراضي زي ما هو)
	blob2 := fasBlob("AA:BB:CC:00:00:35", "10.0.0.35", "hidF", "http://example.com/x")
	req2 := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob2), nil)
	req2.RemoteAddr = "10.0.0.35:5555"
	rec2 := httptest.NewRecorder()
	s.handleFASGet(rec2, req2)
	if strings.Contains(rec2.Body.String(), "querySelectorAll") {
		t.Fatal("سكربت الـQR ظهر من غير QR")
	}
}
