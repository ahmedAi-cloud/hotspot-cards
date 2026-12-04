package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func apiMux(t *testing.T, srv *Server) *http.ServeMux {
	t.Helper()
	m := http.NewServeMux()
	srv.routesAPI(m)
	return m
}

func call(t *testing.T, m *http.ServeMux, method, path string, body []byte, token string) (int, map[string]any) {
	t.Helper()
	var r *http.Request
	if body != nil {
		r = httptest.NewRequest(method, path, bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	if token != "" {
		r.Header.Set("X-Token", token)
	}
	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, r)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestFilesAPI(t *testing.T) {
	srv := testServer(t)
	m := apiMux(t, srv)
	dir := t.TempDir()

	// لازم توكن
	if code, _ := call(t, m, "GET", "/api/files?path="+url.QueryEscape(dir), nil, ""); code != 401 {
		t.Fatalf("من غير توكن متوقع 401، طلع %d", code)
	}

	// رفع ملف
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, _ := w.CreateFormFile("file", "notes.txt")
	_, _ = fw.Write([]byte("hello router"))
	_ = w.Close()
	r := httptest.NewRequest("POST", "/api/files/upload?path="+url.QueryEscape(dir), &buf)
	r.Header.Set("Content-Type", w.FormDataContentType())
	r.Header.Set("X-Token", "t")
	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, r)
	if rec.Code != 200 {
		t.Fatalf("الرفع فشل: %d %s", rec.Code, rec.Body.String())
	}
	if b, err := os.ReadFile(filepath.Join(dir, "notes.txt")); err != nil || string(b) != "hello router" {
		t.Fatalf("الملف مش مكتوب صح: %v %q", err, string(b))
	}

	// قائمة
	code, out := call(t, m, "GET", "/api/files?path="+url.QueryEscape(dir), nil, "t")
	if code != 200 {
		t.Fatalf("القائمة فشلت: %d", code)
	}
	ents, _ := out["entries"].([]any)
	if len(ents) != 1 {
		t.Fatalf("متوقع ملف واحد، طلع %d", len(ents))
	}
	first, _ := ents[0].(map[string]any)
	if first["name"] != "notes.txt" || first["dir"].(bool) {
		t.Fatalf("بيانات الملف غلط: %v", first)
	}

	// تنزيل
	dr := httptest.NewRequest("GET", "/api/files/download?path="+url.QueryEscape(filepath.Join(dir, "notes.txt")), nil)
	dr.Header.Set("X-Token", "t")
	drec := httptest.NewRecorder()
	m.ServeHTTP(drec, dr)
	if drec.Code != 200 || !strings.Contains(drec.Body.String(), "hello router") {
		t.Fatalf("التنزيل فشل: %d", drec.Code)
	}

	// إعادة تسمية + حذف
	body, _ := json.Marshal(map[string]string{"from": filepath.Join(dir, "notes.txt"), "to": filepath.Join(dir, "renamed.txt")})
	if code, out := call(t, m, "POST", "/api/files/rename", body, "t"); code != 200 {
		t.Fatalf("إعادة التسمية فشلت: %d %v", code, out)
	}
	body, _ = json.Marshal(map[string]string{"path": filepath.Join(dir, "renamed.txt")})
	if code, out := call(t, m, "POST", "/api/files/delete", body, "t"); code != 200 {
		t.Fatalf("الحذف فشل: %d %v", code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "renamed.txt")); !os.IsNotExist(err) {
		t.Fatal("الملف لسه موجود بعد الحذف")
	}

	// مجلد مش فاضي مش بيتحذف
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("x"), 0o644)
	body, _ = json.Marshal(map[string]string{"path": dir})
	if code, _ := call(t, m, "POST", "/api/files/delete", body, "t"); code == 200 {
		t.Fatal("حذف مجلد فيه ملفات لازم يرفض")
	}

	// ممنوع الكتابة في /proc
	body, _ = json.Marshal(map[string]string{"path": "/proc/self/x"})
	if code, _ := call(t, m, "POST", "/api/files/mkdir", body, "t"); code == 200 {
		t.Fatal("الكتابة في /proc لازم تترفض")
	}

	// مسار نسبي مرفوض
	if code, _ := call(t, m, "GET", "/api/files?path=etc", nil, "t"); code != 400 {
		t.Fatal("المسار النسبي لازم يترفض")
	}
}

func TestExecAPI(t *testing.T) {
	srv := testServer(t)
	m := apiMux(t, srv)
	body, _ := json.Marshal(map[string]any{"cmd": "echo مرحبا && echo err >&2"})
	code, out := call(t, m, "POST", "/api/exec", body, "t")
	if code != 200 || out["code"].(float64) != 0 {
		t.Fatalf("الأمر فشل: %d %v", code, out)
	}
	if !strings.Contains(out["output"].(string), "مرحبا") || !strings.Contains(out["output"].(string), "err") {
		t.Fatalf("الناتج ناقص: %v", out["output"])
	}

	body, _ = json.Marshal(map[string]any{"cmd": "exit 3"})
	_, out = call(t, m, "POST", "/api/exec", body, "t")
	if out["code"].(float64) != 3 {
		t.Fatalf("كود الخروج مش مظبوط: %v", out["code"])
	}

	body, _ = json.Marshal(map[string]any{"cmd": "   "})
	if code, _ := call(t, m, "POST", "/api/exec", body, "t"); code != 400 {
		t.Fatal("الأمر الفاضي لازم يترفض")
	}

	if code, _ := call(t, m, "POST", "/api/exec", body, ""); code != 401 {
		t.Fatal("الطرفية من غير توكن لازم تترفض")
	}
}

func TestPortalAPI(t *testing.T) {
	srv := testServer(t)
	m := apiMux(t, srv)

	code, out := call(t, m, "GET", "/api/portal", nil, "t")
	if code != 200 {
		t.Fatalf("قراءة التصميم فشلت: %d", code)
	}
	defs, _ := out["defaults"].(map[string]any)
	if !strings.Contains(defs["login"].(string), `name="code"`) {
		t.Fatal("الافتراضي لازم يكون فيه حقل الكود")
	}

	// تصميم بدون فورم الدخول مرفوض
	body, _ := json.Marshal(map[string]string{"login": "<html>hi</html>"})
	if code, _ := call(t, m, "PUT", "/api/portal", body, "t"); code != 400 {
		t.Fatal("تصميم ناقص حقول الدخول لازم يترفض")
	}

	body, _ = json.Marshal(map[string]string{
		"login": `<html><body><form action="/login"><input name="code"></form>{{net}}</body></html>`,
	})
	if code, out := call(t, m, "PUT", "/api/portal", body, "t"); code != 200 {
		t.Fatalf("حفظ التصميم فشل: %d %v", code, out)
	}
	// حفظ الإعدادات مش بيمسح التصميم
	body, _ = json.Marshal(map[string]any{"net_name": "شبكة تانية", "phone": "0100", "card_template": 3})
	if code, out := call(t, m, "PUT", "/api/settings", body, "t"); code != 200 {
		t.Fatalf("حفظ الإعدادات فشل: %d %v", code, out)
	}
	st := srv.store.Settings()
	if st.NetName != "شبكة تانية" {
		t.Fatalf("اسم الشبكة مش اتغير")
	}
	if !strings.Contains(st.PortalLogin, `name="code"`) {
		t.Fatal("حفظ الإعدادات مسح تصميم البوابة")
	}
	if code, _ := call(t, m, "POST", "/api/portal/reset", nil, "t"); code != 200 {
		t.Fatal("الاسترجاع فشل")
	}
	if srv.store.Settings().PortalLogin != "" {
		t.Fatal("الاسترجاع مسحش التصميم")
	}
}

func TestSystemAndBulk(t *testing.T) {
	srv := testServer(t)
	m := apiMux(t, srv)
	code, out := call(t, m, "GET", "/api/system", nil, "t")
	if code != 200 {
		t.Fatalf("صحة الراوتر فشلت: %d", code)
	}
	if _, ok := out["services"].(map[string]any); !ok {
		t.Fatalf("الخدمات ناقصة: %v", out)
	}

	// كارت منتهي بيتعطل، واللي لسه شغال ما يتلمسش
	p := srv.store.Profiles()[0]
	codes, _ := srv.store.GenerateCards(p.ID, 2, "b", "")
	srv.store.mu.Lock()
	srv.store.db.Cards[codes[0]].FirstUsed = time.Now().Unix() - int64(p.ValidityDays+1)*86400
	srv.store.db.Cards[codes[1]].FirstUsed = time.Now().Unix()
	srv.store.mu.Unlock()
	if code, out := call(t, m, "POST", "/api/cards/disable-expired", nil, "t"); code != 200 || out["disabled"].(float64) < 1 {
		t.Fatalf("تعطيل المنتهي فشل: %d %v", code, out)
	}
	if got, _ := srv.store.Card(codes[0]); !got.Disabled {
		t.Fatal("الكارت المنتهي مش اتعطل")
	}
	if got, _ := srv.store.Card(codes[1]); got.Disabled {
		t.Fatal("الكارت الشغال اتعطل غلط")
	}

	// استرجاع نسخة: باقة جديدة + كروتها
	body, _ := json.Marshal(map[string]any{
		"profiles": []map[string]any{{"id": "p-restore", "name": "باقة مسترجعة", "down_kbps": 10240, "up_kbps": 4096, "data_mb": 1024, "validity_days": 1, "price": 10}},
		"cards":    []map[string]any{{"code": "11112222", "profile_id": "p-restore"}, {"code": "33334444", "profile_id": "p-missing"}},
	})
	code, out = call(t, m, "POST", "/api/restore", body, "t")
	if code != 200 || out["cards_added"].(float64) != 1 || out["cards_skipped"].(float64) != 1 {
		t.Fatalf("الاسترجاع غلط: %d %v", code, out)
	}
	if _, ok := srv.store.Card("11112222"); !ok {
		t.Fatal("كارت الاسترجاع مش موجود")
	}
}

func TestSalesReport(t *testing.T) {
	srv := testServer(t)
	m := apiMux(t, srv)
	p, err := srv.store.UpsertProfile(Profile{Name: "باقة تقرير", DownKbps: 10240, UpKbps: 4096, DataMB: 1024, ValidityDays: 1, Price: 50})
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	codes, _ := srv.store.GenerateCards(p.ID, 3, "rep", "")
	srv.store.mu.Lock()
	srv.store.db.Cards[codes[0]].FirstUsed = time.Now().Unix()
	srv.store.db.Cards[codes[1]].FirstUsed = time.Now().Unix()
	srv.store.db.Cards[codes[0]].UsedBytes = 500 * 1024 * 1024
	srv.store.mu.Unlock()

	code, out := call(t, m, "GET", "/api/report/sales", nil, "t")
	if code != 200 {
		t.Fatalf("التقرير فشل: %d %v", code, out)
	}
	total, _ := out["total"].(map[string]any)
	if total["activated"].(float64) != 2 || total["revenue"].(float64) != 100 {
		t.Fatalf("إجمالي التقرير غلط: %v", total)
	}
	if total["used_mb"].(float64) != 500 {
		t.Fatalf("الاستهلاك غلط: %v", total["used_mb"])
	}

	// CSV فيه BOM وهيدر عربي وصف إجمالي
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/report/sales?format=csv", nil)
	req.Header.Set("X-Token", "t")
	m.ServeHTTP(rec, req)
	body := rec.Body.String()
	if rec.Code != 200 || !strings.HasPrefix(body, "\ufeff") || !strings.Contains(body, "الإجمالي") {
		t.Fatalf("CSV غلط: %d %q", rec.Code, body[:min(80, len(body))])
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/csv") {
		t.Fatalf("نوع الملف غلط: %s", ct)
	}

	// تاريخ مقلوب بيترفض
	if code, _ := call(t, m, "GET", "/api/report/sales?from=2026-12-10&to=2026-12-01", nil, "t"); code != 400 {
		t.Fatal("تاريخ النهاية قبل البداية لازم يترفض")
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func TestAuthRateLimitAndExecLock(t *testing.T) {
	srv := testServer(t)
	m := apiMux(t, srv)
	// 10 محاولات غلط = 429 بعدها
	for i := 0; i < authMaxFails; i++ {
		if code, _ := call(t, m, "GET", "/api/stats", nil, "wrong"); code != 401 {
			t.Fatalf("محاولة غلط %d: متوقع 401 طلع %d", i, code)
		}
	}
	if code, _ := call(t, m, "GET", "/api/stats", nil, "wrong"); code != 429 {
		t.Fatalf("بعد %d محاولات متوقع 429، طلع %d", authMaxFails, code)
	}
	// حتى التوكن الصح بيتقفل مؤقتًا من نفس الـIP (عقاب للمحاولات)
	if code, _ := call(t, m, "GET", "/api/stats", nil, "t"); code != 429 {
		t.Fatalf("الحظر لازم يطبّق على نفس الـIP، طلع %d", code)
	}

	// قفل الطرفية من الإعدادات
	srv2 := testServer(t)
	m2 := apiMux(t, srv2)
	st := srv2.store.Settings()
	st.ExecDisabled = true
	if err := srv2.store.SetSettings(st); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"cmd": "echo hi"})
	if code, _ := call(t, m2, "POST", "/api/exec", body, "t"); code != 403 {
		t.Fatalf("الطرفية المقفولة لازم ترفض، طلع %d", code)
	}
}

func TestRenewCard(t *testing.T) {
	srv := testServer(t)
	m := apiMux(t, srv)
	p := srv.store.Profiles()[0]
	codes, _ := srv.store.GenerateCards(p.ID, 1, "rn", "")
	code := codes[0]
	if _, err := srv.store.LoginCard(code, "AA:BB:CC:00:11:22", "10.0.0.30", time.Now().Unix()); err != nil {
		t.Fatalf("login: %v", err)
	}
	srv.store.mu.Lock()
	srv.store.db.Cards[code].UsedBytes = 900 * 1024 * 1024
	srv.store.mu.Unlock()

	st, out := call(t, m, "POST", "/api/cards/"+code+"/renew", nil, "t")
	if st != 200 {
		t.Fatalf("التجديد فشل: %d %v", st, out)
	}
	c, _ := srv.store.Card(code)
	if c.UsedBytes != 0 || c.UsedSec != 0 || c.FirstUsed == 0 || c.Disabled {
		t.Fatalf("الكارت مش متجدد صح: %+v", c)
	}
	// الاستهلاك القديم محفوظ في سجل التجديدات
	if len(c.Renewals) != 1 || c.Renewals[0].UsedBytes != 900*1024*1024 || c.Renewals[0].At == 0 {
		t.Fatalf("سجل التجديد ناقص: %+v", c.Renewals)
	}
	// الجلسة القديمة اتقفلت، فالدخول بجهاز جديد بيشتغل من غير مشاكل
	if _, ok := srv.store.ActiveSessionByMAC("AA:BB:CC:00:11:22"); ok {
		t.Fatal("الجلسة القديمة لسه شغالة بعد التجديد")
	}
	if st, _ := call(t, m, "POST", "/api/cards/99999999/renew", nil, "t"); st != 400 {
		t.Fatal("تجديد كارت مش موجود لازم يرفض")
	}
}
