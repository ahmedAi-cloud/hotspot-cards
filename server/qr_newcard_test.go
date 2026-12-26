package main

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func postLogin(t *testing.T, s *Server, blob, code, tid, ip string) *httptest.ResponseRecorder {
	t.Helper()
	body := url.Values{"fas": {blob}, "code": {code}, "t": {tid}}
	req := httptest.NewRequest("POST", "/login", strings.NewReader(body.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.RemoteAddr = ip + ":5555"
	rec := httptest.NewRecorder()
	s.handleFASLogin(rec, req)
	return rec
}

// مسح QR والجهاز كان على كارت قديم: لو القديم خلصان والـQR لكارت تاني بيتبعت
// لوحده. غير كده صفحة الكارت القديم زي ما هي.
func TestQRNewCardAfterOldOne(t *testing.T) {
	const mac, ip = "AA:BB:CC:00:12:01", "10.0.12.1"
	now := time.Now().Unix()
	for _, tc := range []struct {
		name          string
		old           string // used / expired / live / disabled
		closed, same  bool
		wantAutoLogin bool
	}{
		{"خلص وجلسته مقفولة", "used", true, false, true},
		{"خلص وجلسته لسه مفتوحة", "used", false, false, true},
		{"مدته خلصت ومقفولة", "expired", true, false, true},
		{"مدته خلصت ومفتوحة", "expired", false, false, true},
		{"نفس الكارت الخلصان", "used", true, true, false},
		{"القديم فيه رصيد ومقفول", "live", true, false, false},
		{"القديم فيه رصيد ومفتوح", "live", false, false, false},
		{"القديم متوقف", "disabled", true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testServer(t)
			p, _ := s.store.UpsertProfile(Profile{Name: "ب", DataMB: 100, ValidityDays: 1, SharedUsers: 1})
			codes, _ := s.store.GenerateCards(p.ID, 2, "b", "")
			start := now - 60
			if tc.old == "expired" {
				start = now - 3*86400
			}
			sess := mustLogin(t, s, codes[0], mac, ip, start)
			if tc.old == "used" {
				s.store.ApplyUsage(sess.ID, 60, 100*1024*1024, now)
			}
			if tc.closed {
				s.store.CloseSession(sess.ID, now)
			}
			if tc.old == "disabled" {
				s.store.mu.Lock()
				s.store.db.Cards[normalizeCode(codes[0])].Disabled = true
				s.store.mu.Unlock()
			}
			qr := codes[1]
			if tc.same {
				qr = codes[0]
			}
			qr = normalizeCode(qr)
			blob := fasBlob(mac, ip, "hidN", "http://192.168.1.1/c/"+qr)
			page := fasGetPage(t, s, blob, ip)
			if got := strings.Contains(page, autoSubmitMark); got != tc.wantAutoLogin {
				t.Fatalf("إرسال تلقائي=%v والمفروض %v", got, tc.wantAutoLogin)
			}
			if !tc.wantAutoLogin {
				if strings.Contains(page, `name="code"`) {
					t.Fatal("صفحة الكارت القديم اختفت")
				}
				return
			}
			// والفورم ده بيدخل فعلًا بالكارت الجديد
			if rec := postLogin(t, s, blob, qr, ticketFromPage(page), ip); rec.Code != 302 {
				t.Fatalf("الدخول بالكارت الجديد فشل: %d", rec.Code)
			}
			if a, ok := s.store.ActiveSessionByMAC(mac); !ok || normalizeCode(a.Code) != qr {
				t.Fatal("الجهاز مش على الكارت الجديد")
			}
		})
	}
}

// «كمل» على كارت أيامه خلصت ولسه فيه ميجات: «الكارت خلصان»، مفيش تأكيد.
func TestKmlRefusedWhenDaysExpired(t *testing.T) {
	const mac, ip = "AA:BB:CC:00:12:02", "10.0.12.2"
	s := testServer(t)
	p, _ := s.store.UpsertProfile(Profile{Name: "ب", DataMB: 100, ValidityDays: 1, SharedUsers: 1})
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	now := time.Now().Unix()
	sess := mustLogin(t, s, codes[0], mac, ip, now)
	blob := fasBlob(mac, ip, "hidX", "http://example.com/")
	page := fasGetPage(t, s, blob, ip)
	s.store.mu.Lock()
	s.store.db.Cards[normalizeCode(sess.Code)].FirstUsed = now - 3*86400
	s.store.mu.Unlock()
	if out := pressKml(t, s, blob, ip, page); strings.HasPrefix(out, "REDIRECT") || !strings.Contains(out, cardDoneMsg) {
		t.Fatalf("أكد كارت أيامه خلصت:\n%s", out[:min(len(out), 300)])
	}
}
