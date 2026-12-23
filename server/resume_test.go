package main

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// جهاز كان شغال على كارت لسه فيه رصيد وجلسة اتقفلت: لازم يرجع تلقائي بالباقي
// من الكارت ويشوف صفحة المتبقي — من غير ما يكتب الكود تاني.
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
	req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
	req.RemoteAddr = "10.0.5.11:5555"
	rec := httptest.NewRecorder()
	s.handleFASGet(rec, req)
	page := rec.Body.String()
	if strings.Contains(page, `name="code"`) {
		t.Fatalf("طلب الكود تاني بدل ما يرجع تلقائي:\n%s", page[:min(len(page), 500)])
	}
	if !strings.Contains(page, "status%3Fok%3D1") || !strings.Contains(page, "hc1") {
		t.Fatalf("مفيش تأكيد تلقائي على صفحة المتبقي:\n%s", page[:min(len(page), 700)])
	}
	if _, ok := s.store.ActiveSessionByMAC(mac); !ok {
		t.Fatal("مفيش جلسة جديدة اتفتحت للجهاز")
	}
}

// الكارت خلص: مفيش رجوع تلقائي، صفحة صفر وزر إدخال كارت جديد.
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
	req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
	req.RemoteAddr = "10.0.5.12:5555"
	rec := httptest.NewRecorder()
	s.handleFASGet(rec, req)
	page := rec.Body.String()
	if strings.Contains(page, "status%3Fok%3D1") {
		t.Fatalf("رجّع كارت خلص تلقائي:\n%s", page[:min(len(page), 500)])
	}
	if !strings.Contains(page, "الكارت خلص") || !strings.Contains(page, "إدخال كارت جديد") {
		t.Fatalf("صفحة الصفر مش مظبوطة:\n%s", page[:min(len(page), 700)])
	}
}

// الكارت مفتوح على جهاز تاني (عدد الأجهزة = 1): مفيش رجوع تلقائي، وفورم بالسبب.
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
	req := httptest.NewRequest("GET", "/fas?fas="+url.QueryEscape(blob), nil)
	req.RemoteAddr = "10.0.5.13:5555"
	rec := httptest.NewRecorder()
	s.handleFASGet(rec, req)
	page := rec.Body.String()
	if strings.Contains(page, "status%3Fok%3D1") {
		t.Fatalf("رجّع كارت مشغول على جهاز تاني:\n%s", page[:min(len(page), 500)])
	}
	if !strings.Contains(page, "جهاز تاني") {
		t.Fatalf("مفيش رسالة إن الكارت على جهاز تاني:\n%s", page[:min(len(page), 700)])
	}
}
