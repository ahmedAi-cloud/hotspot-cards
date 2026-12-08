package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

// تاب المتصلين: كل صف لازم يبقى فيه استهلاك الكارت وباقي الباقة (جيجات وأيام)
// مش الجلسة بس، عشان تعرف من الشاشة نفسها فاضل للعميل قد إيه.
func TestActiveShowsCardUsage(t *testing.T) {
	s := testServer(t)
	p, err := s.store.UpsertProfile(Profile{
		Name: "أسبوعي", DownKbps: 5000, UpKbps: 1000, UptimeMin: 10080,
		DataMB: 2048, ValidityDays: 7, SharedUsers: 1, Price: 50,
	})
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	codes, err := s.store.GenerateCards(p.ID, 1, "دفعة", "")
	if err != nil || len(codes) != 1 {
		t.Fatalf("cards: %v", err)
	}
	code := codes[0]
	now := time.Now().Unix()

	s.store.mu.Lock()
	c := s.store.db.Cards[normalizeCode(code)]
	c.FirstUsed = now - 86400 // بدأ من يوم
	c.UsedBytes = 512 * 1024 * 1024
	s.store.db.Sessions["sess-1"] = &Session{
		ID: "sess-1", Code: code, MAC: "AA:BB:CC:DD:EE:FF", IP: "192.168.50.20",
		Start: now - 600, LastSeen: now, LastSec: 600, LastBytes: 100 * 1024 * 1024,
		Active: true,
	}
	s.store.mu.Unlock()

	rec := httptest.NewRecorder()
	s.handleActive(rec, httptest.NewRequest("GET", "/api/active", nil))
	if rec.Code != 200 {
		t.Fatalf("متوقع 200، طلع %d", rec.Code)
	}
	var out struct {
		Active []struct {
			Code            string `json:"code"`
			ProfileName     string `json:"profile_name"`
			CardUsedBytes   int64  `json:"card_used_bytes"`
			CardRemainBytes int64  `json:"card_remain_bytes"`
			CardRemainSec   int64  `json:"card_remain_sec"`
			CardExpiresAt   int64  `json:"card_expires_at"`
		} `json:"active"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("رد غير مفهوم: %v", err)
	}
	if len(out.Active) != 1 {
		t.Fatalf("متوقع متصل واحد، طلع %d", len(out.Active))
	}
	a := out.Active[0]
	if a.ProfileName != "أسبوعي" {
		t.Fatalf("اسم البروفايل ناقص: %+v", a)
	}
	if a.CardUsedBytes != 512*1024*1024 {
		t.Fatalf("استهلاك الكارت غلط: %d", a.CardUsedBytes)
	}
	want := int64(2048-512) * 1024 * 1024
	if a.CardRemainBytes != want {
		t.Fatalf("باقي الجيجات غلط: %d، المفروض %d", a.CardRemainBytes, want)
	}
	if a.CardExpiresAt != now-86400+7*86400 {
		t.Fatalf("تاريخ انتهاء الصلاحية غلط: %d", a.CardExpiresAt)
	}
}

// كارت من غير حدود بيانات ولا وقت: الصف لازم يطلع بسالبة (يعني «بدون حد»)
// مش صفر — الصفر معناه الباقة خلصت.
func TestActiveUnlimitedCardStaysNegative(t *testing.T) {
	s := testServer(t)
	p, err := s.store.UpsertProfile(Profile{Name: "مفتوح", DownKbps: 5000, UpKbps: 1000})
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	codes, err := s.store.GenerateCards(p.ID, 1, "دفعة", "")
	if err != nil || len(codes) != 1 {
		t.Fatalf("cards: %v", err)
	}
	now := time.Now().Unix()
	s.store.mu.Lock()
	c := s.store.db.Cards[normalizeCode(codes[0])]
	c.FirstUsed = now
	s.store.db.Sessions["sess-2"] = &Session{
		ID: "sess-2", Code: codes[0], MAC: "11:22:33:44:55:66", Start: now, LastSeen: now, Active: true,
	}
	s.store.mu.Unlock()

	rec := httptest.NewRecorder()
	s.handleActive(rec, httptest.NewRequest("GET", "/api/active", nil))
	var out struct {
		Active []struct {
			CardRemainBytes int64 `json:"card_remain_bytes"`
			CardRemainSec   int64 `json:"card_remain_sec"`
			CardExpiresAt   int64 `json:"card_expires_at"`
		} `json:"active"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("رد غير مفهوم: %v", err)
	}
	if len(out.Active) != 1 {
		t.Fatalf("متوقع متصل واحد، طلع %d", len(out.Active))
	}
	if out.Active[0].CardRemainBytes != -1 || out.Active[0].CardRemainSec != -1 {
		t.Fatalf("كارت مفتوح لازم يطلع -1: %+v", out.Active[0])
	}
	if out.Active[0].CardExpiresAt != 0 {
		t.Fatalf("كارت من غير صلاحية أيام لازم expires_at = 0: %+v", out.Active[0])
	}
}
