package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// oneDeviceCard: كارت على بروفايل بجهاز واحد.
func oneDeviceCard(t *testing.T, s *Server) string {
	t.Helper()
	p, err := s.store.UpsertProfile(Profile{Name: "جهاز واحد", DownKbps: 2048, UpKbps: 512, DataMB: 1000, ValidityDays: 5, SharedUsers: 1})
	if err != nil {
		t.Fatal(err)
	}
	codes, err := s.store.GenerateCards(p.ID, 1, "b", "")
	if err != nil {
		t.Fatal(err)
	}
	return codes[0]
}

// stubClients: ndsctl وهمي بيرد بالـJSON ده (فاضي = بيفشل).
func stubClients(t *testing.T, s *Server, js string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "ndsctl")
	script := "#!/bin/sh\necho broken\nexit 1\n"
	if js != "" {
		script = "#!/bin/sh\ncat <<'E'\n" + js + "\nE\n"
	}
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	s.nds = &NDS{Path: p}
}

func mustLogin(t *testing.T, s *Server, code, mac, ip string, at int64) Session {
	t.Helper()
	ss, err := s.store.LoginCard(code, mac, ip, at)
	if err != nil {
		t.Fatalf("دخول %s: %v", mac, err)
	}
	return ss
}

// جلسة قفلناها إحنا لصفحة المتبقي مش «جهاز تاني»، والسرعة مابتتقسمش عليها.
// والجلسة المتصلة فعلاً لسه بتمنع.
func TestParkedSessionIsNotAnotherDevice(t *testing.T) {
	s := testServer(t)
	code := oneDeviceCard(t, s)
	now := time.Now().Unix()
	a := mustLogin(t, s, code, "AA:BB:CC:00:10:01", "10.0.10.1", now)
	if _, err := s.store.LoginCard(code, "AA:BB:CC:00:10:02", "10.0.10.2", now); err == nil {
		t.Fatal("جهاز تاني دخل والأول متصل")
	}
	s.store.SetReconnect(a.ID, now)
	b := mustLogin(t, s, code, "AA:BB:CC:00:10:02", "10.0.10.2", now)
	if b.RateDown != 2048 {
		t.Fatalf("السرعة اتقسمت على جلسة مش متصلة: %d", b.RateDown)
	}
}

// الجهاز القديم لو رجع بعد ما الجديد دخل ممنوع يكمّل: الكارت لجهاز واحد.
func TestParkedDeviceCannotReturnBesideNewOne(t *testing.T) {
	s := testServer(t)
	code := oneDeviceCard(t, s)
	now := time.Now().Unix()
	oldMAC, ip := "AA:BB:CC:00:10:03", "10.0.10.3"
	a := mustLogin(t, s, code, oldMAC, ip, now)
	s.store.SetReconnect(a.ID, now)
	mustLogin(t, s, code, "AA:BB:CC:00:10:04", "10.0.10.4", now)

	blob := fasBlob(oldMAC, ip, "hidP", "http://example.com/")
	page := fasGetPage(t, s, blob, ip)
	assertResumePage(t, page)
	out := pressKml(t, s, blob, ip, page)
	if strings.HasPrefix(out, "REDIRECT") || !strings.Contains(out, "جهاز تاني") {
		t.Fatalf("جهازين على كارت لجهاز واحد:\n%s", out[:min(len(out), 400)])
	}
}

// كارت لجهازين: القديم المقفول مؤقتًا بيفضل محتفظ بجلسته لو فيه مكان.
func TestParkedSessionKeptWhenThereIsRoom(t *testing.T) {
	s := testServer(t)
	p, _ := s.store.UpsertProfile(Profile{Name: "جهازين", DownKbps: 2048, UpKbps: 512, DataMB: 1000, SharedUsers: 2})
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	now := time.Now().Unix()
	a := mustLogin(t, s, codes[0], "AA:BB:CC:00:10:05", "10.0.10.5", now)
	s.store.SetReconnect(a.ID, now)
	mustLogin(t, s, codes[0], "AA:BB:CC:00:10:06", "10.0.10.6", now)
	if _, ok := s.store.ActiveSessionByMAC("AA:BB:CC:00:10:05"); !ok {
		t.Fatal("قفل جلسة ليها مكان")
	}
}

// الجهاز اللي قطعناه بيفضل في قايمة openNDS كـPreauthenticated: العلامة لازم
// تفضل. أول ما يبقى Authenticated بيرجع يتحسب جهاز متصل.
func TestReconcileKeepsParkedMarkWhilePreauth(t *testing.T) {
	s := testServer(t)
	code := oneDeviceCard(t, s)
	now := time.Now().Unix()
	mac := "AA:BB:CC:00:10:07"
	a := mustLogin(t, s, code, mac, "10.0.10.7", now)
	s.store.SetReconnect(a.ID, now)
	noCut := func(m string) error { t.Fatalf("قطع %s", m); return nil }
	s.reconcile(map[string]ndsClient{mac: {MAC: mac, State: "Preauthenticated"}}, now, noCut)
	if got, _ := s.store.ActiveSessionByMAC(mac); got == nil || got.ReconnectAt == 0 {
		t.Fatal("العلامة اتمسحت والجهاز لسه على البوابة")
	}
	s.reconcile(map[string]ndsClient{mac: {MAC: mac, State: "Authenticated"}}, now, noCut)
	if got, _ := s.store.ActiveSessionByMAC(mac); got == nil || got.ReconnectAt != 0 {
		t.Fatal("العلامة فضلت والجهاز متصل")
	}
}

// «كمل» بيرجّع الجهاز متصل فورًا: مايتحسبش «مقفول مؤقتًا» لحد دورة الـpoll.
func TestKmlClearsParkedMark(t *testing.T) {
	s := testServer(t)
	code := oneDeviceCard(t, s)
	mac, ip := "AA:BB:CC:00:10:08", "10.0.10.8"
	a := mustLogin(t, s, code, mac, ip, time.Now().Unix())
	s.store.SetReconnect(a.ID, time.Now().Unix())
	blob := fasBlob(mac, ip, "hidC", "http://example.com/")
	if out := pressKml(t, s, blob, ip, fasGetPage(t, s, blob, ip)); !strings.HasPrefix(out, "REDIRECT") {
		t.Fatal("«كمل» ما حوّلش")
	}
	if _, err := s.store.LoginCard(code, "AA:BB:CC:00:10:09", "10.0.10.9", time.Now().Unix()); err == nil {
		t.Fatal("جهاز تاني دخل مكان جهاز لسه راجع")
	}
}

// تليفون غيّر الـMAC: نفس الكارت ونفس الـIP والجلسة القديمة لسه مفتوحة.
func TestResumeClosesRotatedMAC(t *testing.T) {
	const oldMAC, newMAC, ip = "AA:BB:CC:00:11:01", "AA:BB:CC:00:11:02", "10.0.11.1"
	client := func(state string) string {
		return `{"clients":{"aa:bb:cc:00:11:01":{"mac":"aa:bb:cc:00:11:01","state":"` + state + `"}}}`
	}
	for _, tc := range []struct {
		name, json, oldIP string
		resumes           bool
	}{
		{"القديم مش في القايمة", `{"clients":{}}`, ip, true},
		{"القديم واقف على البوابة", client("Preauthenticated"), ip, true},
		{"القديم متصل فعلاً", client("Authenticated"), ip, false},
		{"القايمة ماتقرتش", "", ip, false},
		{"IP مختلف", `{"clients":{}}`, "10.0.11.77", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testServer(t)
			code := oneDeviceCard(t, s)
			now := time.Now().Unix()
			prev := mustLogin(t, s, code, newMAC, ip, now-600)
			s.store.CloseSession(prev.ID, now-300)
			mustLogin(t, s, code, oldMAC, tc.oldIP, now-200)
			stubClients(t, s, tc.json)

			blob := fasBlob(newMAC, ip, "hidM", "http://example.com/")
			out := pressKml(t, s, blob, ip, fasGetPage(t, s, blob, ip))
			if got := strings.HasPrefix(out, "REDIRECT"); got != tc.resumes {
				t.Fatalf("رجع=%v والمفروض %v:\n%s", got, tc.resumes, out[:min(len(out), 300)])
			}
			if _, open := s.store.ActiveSessionByMAC(oldMAC); open == tc.resumes {
				t.Fatalf("الجلسة القديمة مفتوحة=%v", open)
			}
		})
	}
}
