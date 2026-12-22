package main

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// كل reconnect: الجهاز اللي له جلسة شغالة وبيوصل صفحة الدخول تاني (openNDS
// شايفه محتاج توثيق) لازم يتأكد تلقائيًا ويهبط على صفحة المتبقي — مش رسالة
// «انت متصل بالفعل» ولا صفحة نجاح ثابتة.
func TestFASReconnectLandsOnStatusPage(t *testing.T) {
	s := testServer(t)
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	mac := "AA:BB:CC:00:01:01"
	if _, err := s.store.LoginCard(codes[0], mac, "10.0.1.11", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	blob := fasBlob(mac, "10.0.1.11", "hidR", "http://example.com/")
	req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
	req.RemoteAddr = "10.0.1.11:5555"
	rec := httptest.NewRecorder()
	s.handleFASGet(rec, req)
	page := rec.Body.String()
	if !strings.Contains(page, `http-equiv="refresh"`) || !strings.Contains(page, "status%3Fok%3D1") {
		t.Fatalf("reconnect مش بيرجع على صفحة المتبقي:\n%s", page[:min(len(page), 700)])
	}
	// والحدود بتتبعت بالباقي من الكارت مش بالرصيد الأصلي
	if !strings.Contains(page, "hc1%7C"+codes[0]) && !strings.Contains(page, "hc1|"+codes[0]) {
		t.Fatalf("الـcustom مش مبعوت في إعادة التأكيد:\n%s", page[:min(len(page), 700)])
	}
}

// كارت خلص: صفحة المتبقي بصفر + زر «إدخال كارت جديد»، مش فورم فاضي ولا صفحة بيضا.
func TestFASExhaustedCardShowsZeroAndLoginButton(t *testing.T) {
	s := testServer(t)
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	mac := "AA:BB:CC:00:01:02"
	sess, err := s.store.LoginCard(codes[0], mac, "10.0.1.12", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	// نستهلك الباقة كلها ونقفل الجلسة (زي ما بيحصل لما الكارت يخلص)
	s.store.ApplyUsage(sess.ID, 60, int64(p.DataMB)*1024*1024, time.Now().Unix())
	s.store.CloseSession(sess.ID, time.Now().Unix())

	blob := fasBlob(mac, "10.0.1.12", "hidX", "http://example.com/")
	req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
	req.RemoteAddr = "10.0.1.12:5555"
	rec := httptest.NewRecorder()
	s.handleFASGet(rec, req)
	page := rec.Body.String()
	if !strings.Contains(page, "الكارت خلص") {
		t.Fatalf("صفحة الكارت اللي خلص مش بتقول خلص:\n%s", page[:min(len(page), 800)])
	}
	if !strings.Contains(page, "إدخال كارت جديد") {
		t.Fatalf("مفيش زر إدخال كارت جديد:\n%s", page[:min(len(page), 800)])
	}
	if !strings.Contains(page, "المتبقي من الباقة") {
		t.Fatalf("صفحة الصفر مش فيها المتبقي:\n%s", page[:min(len(page), 800)])
	}
	// مفيش تحويل تلقائي لـopenNDS (الكارت خلص، مفيش رصيد نأكده)
	if strings.Contains(page, "status%3Fok%3D1") {
		t.Fatal("الكارت اللي خلص اتعمل له إعادة تأكيد — المفروض صفحة صفر بس")
	}
}

// /status بعد التوثيق: بتقول «انت متصل» وبتعرض المتبقي.
func TestStatusPageAfterAuth(t *testing.T) {
	s := testServer(t)
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	mac := "AA:BB:CC:00:01:03"
	if _, err := s.store.LoginCard(codes[0], mac, "10.0.1.13", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	s.neigh = func(string) (string, error) { return mac, nil }
	req := httptest.NewRequest("GET", "/status?ok=1&go="+url.QueryEscape("http://example.com/x"), nil)
	req.RemoteAddr = "10.0.1.13:5555"
	rec := httptest.NewRecorder()
	s.handleFASStatus(rec, req)
	page := rec.Body.String()
	for _, want := range []string{"انت متصل", "المتبقي من الباقة", "المتبقي من الوقت", "الأيام المتبقية", "example.com/x"} {
		if !strings.Contains(page, want) {
			t.Fatalf("صفحة /status مفيهاش %q:\n%s", want, page[:min(len(page), 900)])
		}
	}
}
