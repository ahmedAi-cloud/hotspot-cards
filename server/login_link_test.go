package main

import (
	"html"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

var fasFieldRe = regexp.MustCompile(`name="fas" value="([^"]*)"`)

func fasField(t *testing.T, page string) string {
	t.Helper()
	m := fasFieldRe.FindStringSubmatch(page)
	if m == nil {
		t.Fatalf("مفيش حقل fas في الفورم:\n%s", page[:min(len(page), 500)])
	}
	return html.UnescapeString(m[1])
}

// GET /fas?login=1 لازم يطلع فورم فيه حقل fas مش فاضي — سواء الرابط فيه البلوب
// أو لأ (زرار من /status أو /prices). قبل كده الحقل كان فاضي و/login بيرفض
// بـ«افتح الصفحة من الشبكة الأول».
func TestFASLoginFormHasFasField(t *testing.T) {
	s := testServer(t)
	const mac, ip = "AA:BB:CC:00:07:01", "10.0.7.11"
	s.neigh = func(q string) (string, error) {
		if q == ip {
			return mac, nil
		}
		return "", nil
	}

	// 1) من غير بلوب: الحقل بيتبني من جدول الجيران
	req := httptest.NewRequest("GET", "/fas?login=1", nil)
	req.RemoteAddr = ip + ":5555"
	rec := httptest.NewRecorder()
	s.handleFASGet(rec, req)
	page := rec.Body.String()
	raw := fasField(t, page)
	if raw == "" {
		t.Fatalf("حقل fas فاضي في /fas?login=1:\n%s", page[:min(len(page), 500)])
	}
	if got := parseFAS(raw); got.ClientMAC != mac || got.ClientIP != ip {
		t.Fatalf("البلوب المبني غلط: %+v", got)
	}

	// والفورم ده لازم ينجح في /login فعلاً (مش «افتح الصفحة من الشبكة»)
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	body := url.Values{"fas": {raw}, "code": {codes[0]}, "t": {ticketFromPage(page)}}
	req2 := httptest.NewRequest("POST", "/login", strings.NewReader(body.Encode()))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req2.RemoteAddr = ip + ":5555"
	rec2 := httptest.NewRecorder()
	s.handleFASLogin(rec2, req2)
	out := rec2.Body.String()
	if strings.Contains(out, "افتح الصفحة من الشبكة") || rec2.Code >= 400 {
		t.Fatalf("الدخول من الفورم اترفض (%d):\n%s", rec2.Code, out[:min(len(out), 500)])
	}
	if _, ok := s.store.ActiveSessionByMAC(mac); !ok {
		t.Fatal("الدخول ماعملش جلسة")
	}

	// 2) بالبلوب في الرابط: نفس البلوب بيرجع في الحقل (عشان مسار openNDS بالـhid)
	blob := fasBlob("AA:BB:CC:00:07:02", "10.0.7.12", "hidL", "http://example.com/")
	s.neigh = nil
	req = httptest.NewRequest("GET", "/fas?login=1&fas="+url.QueryEscape(blob), nil)
	req.RemoteAddr = "10.0.7.12:5555"
	rec = httptest.NewRecorder()
	s.handleFASGet(rec, req)
	if got := fasField(t, rec.Body.String()); got != blob {
		t.Fatalf("البلوب ما اتنقلش للفورم: %q", got)
	}
}

// الزراير الأربعة اللي بتودّي للفورم لازم تحمل البلوب لما يكون موجود.
func TestLoginLinksCarryBlob(t *testing.T) {
	s := testServer(t)
	st := s.store.Settings()
	blob := fasBlob("AA:BB:CC:00:07:03", "10.0.7.13", "hidK", "http://example.com/")
	want := html.EscapeString("/fas?login=1&fas=" + url.QueryEscape(blob))
	info := parseFAS(blob)

	// صفحة الحالة والكارت فيه رصيد: مفيش زرار كارت جديد خالص
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	sess, err := s.store.LoginCard(codes[0], info.ClientMAC, info.ClientIP, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	c, _ := s.store.Card(codes[0])
	if out := s.portalStatus(st, info, &sess, c, &p, "", "", ""); strings.Contains(out, "login=1") {
		t.Fatalf("متصل والكارت فيه رصيد وظهر زرار كارت جديد:\n%s", out)
	}
	// صفحة الكارت الخلصان: «إدخال كارت جديد»
	s.store.ApplyUsage(sess.ID, 60, int64(p.DataMB)*1024*1024, time.Now().Unix())
	rec := httptest.NewRecorder()
	s.lastCardPage(rec, st, info, &sess)
	if !strings.Contains(rec.Body.String(), want) {
		t.Fatalf("«إدخال كارت جديد» من غير البلوب:\n%s", rec.Body.String())
	}
	// صفحة الأسعار: «رجوع للدخول» (الافتراضية والقالب)
	if out := s.portalPrices(st, info); !strings.Contains(out, want) {
		t.Fatalf("«رجوع للدخول» من غير البلوب:\n%s", out)
	}
	st.PortalPrices = pricesStarterTemplate()
	if out := s.portalPrices(st, info); !strings.Contains(out, want) {
		t.Fatalf("قالب الأسعار: «رجوع للدخول» من غير البلوب:\n%s", out)
	}
	// والأسعار بتستلم البلوب من الرابط
	req := httptest.NewRequest("GET", "/prices?fas="+url.QueryEscape(blob), nil)
	rec = httptest.NewRecorder()
	s.handleFASPrices(rec, req)
	if !strings.Contains(rec.Body.String(), want) {
		t.Fatal("/prices?fas= ما نقلش البلوب لزرار الرجوع")
	}
}
