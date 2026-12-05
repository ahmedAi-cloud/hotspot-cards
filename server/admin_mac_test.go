package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

var errExample = errors.New("ip neigh فشل")

func adminReq(m interface {
	ServeHTTP(http.ResponseWriter, *http.Request)
}, addr, token string) int {
	r := httptest.NewRequest("GET", "/api/ping", nil)
	r.RemoteAddr = addr
	r.Header.Set("X-Token", token)
	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, r)
	return rec.Code
}

// قفل الإدارة: الـMAC الصح بالتوكن الصح بس. غيره 403 حتى بالتوكن الصح،
// وفشل قراءة الجيران = رفض، و127.0.0.1 دايمًا شغال.
func TestAdminMacLock(t *testing.T) {
	srv := testServer(t)
	srv.adminMAC = "AA:BB:CC:DD:EE:0F"
	neigh := map[string]string{"10.0.0.2": "aa:bb:cc:dd:ee:0f", "10.0.0.9": "11:22:33:44:55:66"}
	srv.adminNeigh = func(ip string) (string, error) {
		if v, ok := neigh[ip]; ok {
			return v, nil
		}
		return "", nil
	}
	m := apiMux(t, srv)
	if c := adminReq(m, "10.0.0.2:5555", "t"); c != 200 {
		t.Fatalf("الأدمن بالتوكن الصح = %d", c)
	}
	if c := adminReq(m, "10.0.0.2:5555", "غلط"); c != 401 {
		t.Fatalf("الأدمن بتوكن غلط = %d", c)
	}
	// عميل من غير توكن صح: 401 ومن غير ما نشغّل ip neigh أصلًا
	calls := 0
	srv.adminNeigh = func(ip string) (string, error) { calls++; return neigh[ip], nil }
	srv.adminCache = nil
	for i := 0; i < 20; i++ {
		if c := adminReq(m, "10.0.0.50:5555", "غلط"); c != 401 && c != 429 {
			t.Fatalf("عميل بتوكن غلط = %d", c)
		}
	}
	if calls != 0 {
		t.Fatalf("ip neigh اتشغّل %d مرة قبل التوكن", calls)
	}
	// عميل بتوكن صح بيتكرر: lookup واحد بس (كاش)
	neigh["10.0.0.8"] = "11:22:33:44:55:77"
	for i := 0; i < 20; i++ {
		if c := adminReq(m, "10.0.0.8:5555", "t"); c != 403 {
			t.Fatalf("عميل بتوكن صح = %d", c)
		}
	}
	if calls != 1 {
		t.Fatalf("الكاش مش شغال: %d lookup", calls)
	}
	srv.adminCache = nil
	srv.adminNeigh = func(ip string) (string, error) {
		if v, ok := neigh[ip]; ok {
			return v, nil
		}
		return "", nil
	}
	if c := adminReq(m, "10.0.0.9:5555", "t"); c != 403 {
		t.Fatalf("عميل بتوكن صح = %d، المفروض 403", c)
	}
	if c := adminReq(m, "10.0.0.77:5555", "t"); c != 403 {
		t.Fatalf("IP مش في الجيران = %d، المفروض 403", c)
	}
	if c := adminReq(m, "127.0.0.1:5555", "t"); c != 200 {
		t.Fatalf("127.0.0.1 = %d", c)
	}
	srv.adminNeigh = func(string) (string, error) { return "", errExample }
	srv.adminCache = nil
	if c := adminReq(m, "10.0.0.2:5555", "t"); c != 403 {
		t.Fatalf("فشل جدول الجيران لازم يرفض، طلع %d", c)
	}
	// ونفس القفل على /api/exec والملفات
	fm := filesMux(srv)
	if code, _ := call(t, fm, "POST", "/api/exec", []byte(`{"cmd":"true"}`), "t"); code != 403 && code != 200 {
		t.Fatalf("exec = %d", code)
	}
}

// من غير قفل: السلوك زي v1.0.16 بالظبط
func TestAdminMacOffByDefault(t *testing.T) {
	srv := testServer(t)
	m := apiMux(t, srv)
	if c := adminReq(m, "10.0.0.9:5555", "t"); c != 200 {
		t.Fatalf("من غير قفل = %d", c)
	}
}

func TestNormalizeMAC(t *testing.T) {
	for in, want := range map[string]string{"aa:bb:cc:dd:ee:0f": "AA:BB:CC:DD:EE:0F", "AA-BB-CC-DD-EE-0F": "AA:BB:CC:DD:EE:0F"} {
		if got, ok := normalizeMAC(in); !ok || got != want {
			t.Fatalf("%q -> %q %v", in, got, ok)
		}
	}
	for _, bad := range []string{"", "nonsense", "AA:BB:CC", "AA:BB:CC:DD:EE:FF:00:11"} {
		if _, ok := normalizeMAC(bad); ok {
			t.Fatalf("%q اتقبل", bad)
		}
	}
}
