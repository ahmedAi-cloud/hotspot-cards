package main

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// تصدير الكروت CSV: عنوان، BOM، عربي، واقتباس الخانات اللي فيها فاصلة أو علامة تنصيص.
func TestCardsCSVExport(t *testing.T) {
	s := testServer(t)
	p, err := s.store.UpsertProfile(Profile{
		Name: "يومي", DownKbps: 5000, UpKbps: 1000, UptimeMin: 1440,
		DataMB: 1000, ValidityDays: 1, SharedUsers: 1, Price: 10,
	})
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	if _, err := s.store.GenerateCards(p.ID, 2, "دفعة, تجريبية", `ملاحظة "مهمة"`); err != nil {
		t.Fatalf("cards: %v", err)
	}

	req := httptest.NewRequest("GET", "/api/cards.csv", nil)
	rec := httptest.NewRecorder()
	s.handleCardsCSV(rec, req)

	if rec.Code != 200 {
		t.Fatalf("متوقع 200، طلع %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/csv") {
		t.Fatalf("content-type غلط: %q", ct)
	}
	body := rec.Body.String()
	if !strings.HasPrefix(body, "\ufeff") {
		t.Fatalf("الملف من غير BOM — Excel هيعرض العربي بايظ")
	}
	lines := strings.Split(strings.TrimRight(body, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("متوقع صف عنوان + كارتين = 3 سطور، طلع %d", len(lines))
	}
	row := lines[1]
	if !strings.Contains(row, `"دفعة, تجريبية"`) {
		t.Fatalf("اسم الدفعة فيه فاصلة ولازم يكون بين علامات تنصيص: %s", row)
	}
	if !strings.Contains(row, `"ملاحظة ""مهمة"""`) {
		t.Fatalf("الملاحظة فيها علامة تنصيص ولازم تتضاعف: %s", row)
	}
	if !strings.Contains(row, "جديد") {
		t.Fatalf("حالة الكارت لازم تكون عربي: %s", row)
	}
	if !strings.Contains(row, "يومي") {
		t.Fatalf("اسم البروفايل ناقص: %s", row)
	}
}

// الفلتر بيوصل للتصدير: كارت واحد بس لما نفلتر بحالة.
func TestCardsCSVHonoursFilters(t *testing.T) {
	s := testServer(t)
	p, err := s.store.UpsertProfile(Profile{Name: "أسبوعي", DownKbps: 5000, UpKbps: 1000, UptimeMin: 10080})
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	if _, err := s.store.GenerateCards(p.ID, 3, "دفعة أ", ""); err != nil {
		t.Fatalf("cards: %v", err)
	}
	req := httptest.NewRequest("GET", "/api/cards.csv?status=disabled", nil)
	rec := httptest.NewRecorder()
	s.handleCardsCSV(rec, req)
	lines := strings.Split(strings.TrimRight(rec.Body.String(), "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("مفيش كروت معطلة، متوقع سطر العنوان بس، طلع %d سطور", len(lines))
	}

	req = httptest.NewRequest("GET", "/api/cards.csv?batch="+url.QueryEscape("دفعة أ"), nil)
	rec = httptest.NewRecorder()
	s.handleCardsCSV(rec, req)
	lines = strings.Split(strings.TrimRight(rec.Body.String(), "\n"), "\n")
	if len(lines) != 4 {
		t.Fatalf("متوقع 3 كروت + العنوان، طلع %d سطور", len(lines))
	}
}
