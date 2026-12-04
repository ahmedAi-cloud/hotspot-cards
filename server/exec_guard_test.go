package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func filesMux(srv *Server) *http.ServeMux {
	m := http.NewServeMux()
	srv.routesFiles(m)
	return m
}

// الأمر لازم يتقطع فعلًا عند انتهاء الوقت: قبل كده sleep 30 مع timeout 2
// كان بيرجع بعد 30 ثانية، لأن القتل كان بيوصل للـsh بس والأمر بيفضل ماسك الأنبوب.
func TestExecTimeoutKillsCommand(t *testing.T) {
	srv := testServer(t)
	m := filesMux(srv)
	start := time.Now()
	code, out := call(t, m, "POST", "/api/exec", []byte(`{"cmd":"sleep 30","timeout_sec":2}`), "t")
	el := time.Since(start)
	if code != 200 {
		t.Fatalf("status = %d", code)
	}
	if el > 10*time.Second {
		t.Fatalf("الأمر رجع بعد %v — التايم أوت مش شغال", el)
	}
	if got, _ := out["code"].(float64); got != 124 {
		t.Fatalf("code = %v، المفروض 124 (اتقطع)", out["code"])
	}
}

// الحاجز واحد لكل المسارات: IP بياخد 429 على /api/exec كمان، مش 401 للأبد.
func TestExecRateLimited(t *testing.T) {
	srv := testServer(t)
	m := filesMux(srv)
	var last int
	for i := 0; i < authMaxFails+2; i++ {
		last, _ = call(t, m, "POST", "/api/exec", []byte(`{"cmd":"true"}`), "غلط")
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("بعد %d محاولة غلط الحالة %d، المفروض 429", authMaxFails+2, last)
	}
	// ونفس الحاجز على مسار ملفات تاني
	if code, _ := call(t, m, "GET", "/api/files?path=/", nil, "غلط"); code != http.StatusTooManyRequests {
		t.Fatalf("/api/files = %d، المفروض 429", code)
	}
}

// تقرير المبيعات بيتحسب بتوقيت القاهرة مش بتوقيت الراوتر (UTC).
func TestSalesDayUsesCairo(t *testing.T) {
	loc := bizLoc()
	if name := loc.String(); name != "Africa/Cairo" && name != "EET" {
		t.Fatalf("منطقة التقرير = %s", name)
	}
	// 23:30 UTC يوم 1 = 01:30 بتوقيت القاهرة يوم 2
	utc := time.Date(2026, 3, 1, 23, 30, 0, 0, time.UTC)
	if day := utc.In(loc).Format("2006-01-02"); day != "2026-03-02" {
		t.Fatalf("يوم البيع = %s، المفروض 2026-03-02", day)
	}
	_ = httptest.NewRecorder()
}
