package main

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------- تقرير المبيعات ----------

type salesDay struct {
	Day       string  `json:"day"`
	Activated int     `json:"activated"`
	Revenue   float64 `json:"revenue"`
	UsedMB    int64   `json:"used_mb"`
}

// bizLoc: يوم المبيعات بيتحسب بتوقيت القاهرة مش بتوقيت الراوتر (الراوتر UTC
// افتراضيًا، فكان يوم البيع بيتزحزح ساعتين ويدخل في يوم تاني).
func bizLoc() *time.Location {
	if l, err := time.LoadLocation("Africa/Cairo"); err == nil {
		return l
	}
	// لو قاعدة المناطق مش موجودة على الراوتر: توقيت القاهرة الصيفي/الشتوي
	// ثابت على +2 معظم السنة، وده أحسن من UTC.
	return time.FixedZone("EET", 2*60*60)
}

// parseDay: يقبل YYYY-MM-DD ويرجّع بداية اليوم بتوقيت القاهرة.
func parseDay(raw string, def time.Time) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return def
	}
	if t, err := time.ParseInLocation("2006-01-02", raw, bizLoc()); err == nil {
		return t
	}
	return def
}

// salesReport: الكروت اللي اتباعت (أول استخدام) في الفترة، والإيراد حسب سعر
// الباقة، والاستهلاك الفعلي.
func (s *Server) salesReport(from, to time.Time) ([]salesDay, salesDay) {
	profiles := map[string]Profile{}
	for _, p := range s.store.Profiles() {
		profiles[p.ID] = p
	}
	views, _ := s.store.Cards(CardFilter{Limit: 100000})
	days := map[string]*salesDay{}
	var total salesDay
	for _, c := range views {
		if c.FirstUsed <= 0 {
			continue
		}
		t := time.Unix(c.FirstUsed, 0).In(bizLoc())
		if t.Before(from) || !t.Before(to) {
			continue
		}
		key := t.Format("2006-01-02")
		d := days[key]
		if d == nil {
			d = &salesDay{Day: key}
			days[key] = d
		}
		d.Activated++
		total.Activated++
		if p, ok := profiles[c.ProfileID]; ok {
			d.Revenue += p.Price
			total.Revenue += p.Price
		}
		d.UsedMB += c.UsedBytes / (1024 * 1024)
		total.UsedMB += c.UsedBytes / (1024 * 1024)
	}
	out := make([]salesDay, 0, len(days))
	for _, d := range days {
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Day < out[j].Day })
	return out, total
}

func (s *Server) handleSalesReport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	now := time.Now().In(bizLoc())
	from := parseDay(q.Get("from"), now.AddDate(0, 0, -30))
	to := parseDay(q.Get("to"), now)
	if !to.After(from) {
		writeErr(w, 400, "تاريخ النهاية لازم يكون بعد البداية")
		return
	}
	days, total := s.salesReport(from, to.AddDate(0, 0, 1))
	if q.Get("format") == "csv" {
		var b strings.Builder
		b.WriteString("التاريخ,كروت اتباعت,الإيراد,الاستهلاك (ميجا)\n")
		for _, d := range days {
			fmt.Fprintf(&b, "%s,%d,%s,%d\n", d.Day, d.Activated,
				strconv.FormatFloat(d.Revenue, 'f', 2, 64), d.UsedMB)
		}
		fmt.Fprintf(&b, "الإجمالي,%d,%s,%d\n", total.Activated,
			strconv.FormatFloat(total.Revenue, 'f', 2, 64), total.UsedMB)
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition",
			fmt.Sprintf("attachment; filename=\"sales-%s-%s.csv\"",
				from.Format("2006-01-02"), to.Format("2006-01-02")))
		_, _ = w.Write([]byte("\ufeff" + b.String())) // BOM عشان Excel يفتح العربي
		return
	}
	writeJSON(w, 200, map[string]any{
		"ok": true, "from": from.Format("2006-01-02"), "to": to.Format("2006-01-02"),
		"days": days, "total": total,
	})
}
