package main

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const autoSubmitMark = "qrsent:"

// الكود من الـQR: الصفحة بتبعت الفورم لوحدها، في الصفحة الأصلية والتصميم
// المخصص. أي حالة تانية (كتابة بالإيد، خطأ، ?login=1) الزرار زي ما هو.
func TestQRAutoSubmit(t *testing.T) {
	const ip, qr = "10.0.0.41", "http://192.168.1.1/c/12345678"
	custom := `<html><body><form method="post" action="/login"><input type="hidden" name="fas" value="{{raw}}"><input type="hidden" name="t" value="{{tid}}"><input type="text" name="code"></form></body></html>`
	for _, tpl := range []string{"", custom} {
		s := testServer(t)
		st := s.store.Settings()
		st.PortalLogin = tpl
		if err := s.store.SetSettings(st); err != nil {
			t.Fatal(err)
		}
		get := func(origin, extra string) (string, string) {
			blob := fasBlob("AA:BB:CC:00:00:41", ip, "hidA", origin)
			req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob)+extra, nil)
			req.RemoteAddr = ip + ":5555"
			rec := httptest.NewRecorder()
			s.handleFASGet(rec, req)
			return blob, rec.Body.String()
		}

		blob, page := get(qr, "")
		if strings.Count(page, autoSubmitMark) != 1 {
			t.Fatalf("مفيش إرسال تلقائي من الـQR (مخصص=%v)", tpl != "")
		}
		if _, p := get("http://example.com/x", ""); strings.Contains(p, autoSubmitMark) {
			t.Fatal("إرسال تلقائي من غير QR")
		}
		if _, p := get(qr, "&login=1"); strings.Contains(p, autoSubmitMark) {
			t.Fatal("إرسال تلقائي في «إدخال كارت جديد» — هيبعت الكارت القديم تاني")
		}

		// الكود مش موجود: صفحة الخطأ مابتبعتش تاني
		body := url.Values{"fas": {blob}, "code": {"12345678"}, "t": {ticketFromPage(page)}}
		req := httptest.NewRequest("POST", "/login", strings.NewReader(body.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.RemoteAddr = ip + ":5555"
		rec := httptest.NewRecorder()
		s.handleFASLogin(rec, req)
		out := rec.Body.String()
		if !strings.Contains(out, `name="code"`) || strings.Contains(out, autoSubmitMark) {
			t.Fatalf("صفحة الخطأ بتبعت الكود تاني (مخصص=%v)", tpl != "")
		}
	}
}
