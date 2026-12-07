package main

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// تصدير الكروت CSV — نفس فلاتر تاب «الكروت» في التطبيق (بحث، حالة، دفعة، بروفايل).
// الملف بيتفتح في Excel عادي: UTF-8 مع BOM عشان العربي يظهر صح.

// cardStatusAr: اسم الحالة بالعربي زي ما التطبيق بيعرضها.
var cardStatusAr = map[string]string{
	"new":      "جديد",
	"active":   "نشط",
	"used":     "خلص",
	"disabled": "معطل",
	"expired":  "منتهي",
}

// csvLine: سطر CSV بأقواس تنصيص لو الخانة فيها فاصلة أو علامة تنصيص أو سطر جديد.
func csvLine(fields []string) string {
	out := make([]string, len(fields))
	for i, f := range fields {
		if strings.ContainsAny(f, ",\"\n\r") {
			f = `"` + strings.ReplaceAll(f, `"`, `""`) + `"`
		}
		out[i] = f
	}
	return strings.Join(out, ",") + "\n"
}

// remainText: المتبقي على الكارت بالعربي (بيانات لو فيه حد بيانات، وإلا وقت، وإلا بدون حد).
func remainText(v CardView) string {
	switch {
	case v.RemainBytes >= 0:
		mb := float64(v.RemainBytes) / (1024 * 1024)
		if mb >= 1024 {
			return fmt.Sprintf("%.1f جيجا", mb/1024)
		}
		return fmt.Sprintf("%.0f ميجا", mb)
	case v.RemainSec >= 0:
		h := float64(v.RemainSec) / 3600
		if h >= 1 {
			return fmt.Sprintf("%.1f ساعة", h)
		}
		return fmt.Sprintf("%.0f دقيقة", float64(v.RemainSec)/60)
	}
	return "بدون حد"
}

func (s *Server) handleCardsCSV(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	cards, _ := s.store.Cards(CardFilter{
		Q: q.Get("q"), Exact: q.Get("code"), Batch: q.Get("batch"),
		Status: q.Get("status"), Profile: q.Get("profile"),
		Limit: 100000,
	})
	loc := bizLoc()
	var b strings.Builder
	b.WriteString("الكود,البروفايل,الحالة,الدفعة,الملاحظة,أول استخدام," +
		"الوقت المستخدم (دقيقة),البيانات المستخدمة (ميجا),المتبقي,الصلاحية لحد\n")
	for _, c := range cards {
		first := ""
		if c.FirstUsed > 0 {
			first = time.Unix(c.FirstUsed, 0).In(loc).Format("2006-01-02 15:04")
		}
		expires := ""
		if c.ExpiresAt > 0 {
			expires = time.Unix(c.ExpiresAt, 0).In(loc).Format("2006-01-02 15:04")
		}
		b.WriteString(csvLine([]string{
			c.Code,
			c.ProfileName,
			cardStatusAr[c.Status],
			c.Batch,
			c.Note,
			first,
			strconv.FormatInt(c.UsedSec/60, 10),
			strconv.FormatInt(c.UsedBytes/(1024*1024), 10),
			remainText(c),
			expires,
		}))
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition",
		fmt.Sprintf("attachment; filename=\"cards-%s.csv\"", time.Now().In(loc).Format("2006-01-02")))
	_, _ = w.Write([]byte("\ufeff" + b.String())) // BOM عشان Excel يفتح العربي
}
