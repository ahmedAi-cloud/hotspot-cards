package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

// قائمة الدفعات: كل دفعة بعددها، والأحدث الأول، والكروت اللي من غير اسم في الآخر.
func TestBatchesList(t *testing.T) {
	s := testServer(t)
	p, err := s.store.UpsertProfile(Profile{Name: "يومي", DownKbps: 5000, UpKbps: 1000, UptimeMin: 1440, Price: 10})
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	if _, err := s.store.GenerateCards(p.ID, 2, "دفعة قديمة", ""); err != nil {
		t.Fatalf("cards: %v", err)
	}
	// نأخّر الدفعة الأولى ثانية عشان الترتيب يبقى واضح
	s.store.mu.Lock()
	for _, c := range s.store.db.Cards {
		if c.Batch == "دفعة قديمة" {
			c.CreatedAt -= 60
		}
	}
	s.store.mu.Unlock()
	if _, err := s.store.GenerateCards(p.ID, 3, "دفعة جديدة", ""); err != nil {
		t.Fatalf("cards: %v", err)
	}
	if _, err := s.store.GenerateCards(p.ID, 1, "", ""); err != nil {
		t.Fatalf("cards: %v", err)
	}

	rec := httptest.NewRecorder()
	s.handleBatches(rec, httptest.NewRequest("GET", "/api/batches", nil))
	if rec.Code != 200 {
		t.Fatalf("متوقع 200، طلع %d", rec.Code)
	}
	var out struct {
		OK      bool `json:"ok"`
		Batches []struct {
			Batch       string `json:"batch"`
			Count       int    `json:"count"`
			NewCount    int    `json:"new_count"`
			ProfileName string `json:"profile_name"`
		} `json:"batches"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("رد غير مفهوم: %v", err)
	}
	if len(out.Batches) != 3 {
		t.Fatalf("متوقع 3 دفعات، طلع %d", len(out.Batches))
	}
	if out.Batches[0].Batch != "دفعة جديدة" || out.Batches[0].Count != 3 {
		t.Fatalf("الدفعة الأحدث المفروض تكون الأولي بعددها: %+v", out.Batches[0])
	}
	if out.Batches[1].Batch != "دفعة قديمة" || out.Batches[1].Count != 2 {
		t.Fatalf("الترتيب بالأحدث مش مظبوط: %+v", out.Batches[1])
	}
	if out.Batches[2].Batch != "" {
		t.Fatalf("الكروت اللي من غير اسم دفعة المفروض تكون في الآخر: %+v", out.Batches[2])
	}
	if out.Batches[0].ProfileName != "يومي" || out.Batches[0].NewCount != 3 {
		t.Fatalf("اسم البروفايل أو عدد الجديد ناقص: %+v", out.Batches[0])
	}
}

// التوقيت بيتأكد إن created_at بيطلع من الكروت نفسها مش من ساعة الاختبار.
func TestBatchesCreatedAt(t *testing.T) {
	s := testServer(t)
	p, err := s.store.UpsertProfile(Profile{Name: "شهري"})
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	if _, err := s.store.GenerateCards(p.ID, 1, "دفعة", ""); err != nil {
		t.Fatalf("cards: %v", err)
	}
	rec := httptest.NewRecorder()
	s.handleBatches(rec, httptest.NewRequest("GET", "/api/batches", nil))
	var out struct {
		Batches []struct {
			CreatedAt int64 `json:"created_at"`
		} `json:"batches"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("رد غير مفهوم: %v", err)
	}
	if len(out.Batches) != 1 || out.Batches[0].CreatedAt <= 0 {
		t.Fatalf("created_at لازم يكون وقت التوليد: %+v", out.Batches)
	}
	if time.Since(time.Unix(out.Batches[0].CreatedAt, 0)) > time.Hour {
		t.Fatalf("created_at بعيد عن الوقت الحالي")
	}
}
