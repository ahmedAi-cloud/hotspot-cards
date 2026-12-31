package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

type fasInfo struct {
	ClientIP   string
	ClientMAC  string
	Gateway    string
	GatewayIP  string
	GatewayURL string
	AuthDir    string
	OriginURL  string
	HID        string
	Raw        string
	PortalHost string // الهوست اللي العميل فتح منه الصفحة (عشان نعرض عنوان صفحة الحالة)
}

// parseFAS: المستوى 1 بيبعت الـ query string base64، والمستوى 0 بيبعتها خام.
func parseFAS(raw string) fasInfo {
	info := fasInfo{Raw: raw}
	s := strings.ReplaceAll(raw, " ", "+")
	text := ""
	if dec, err := base64.StdEncoding.DecodeString(s); err == nil {
		text = string(dec)
	} else if dec2, err2 := base64.RawStdEncoding.DecodeString(s); err2 == nil {
		text = string(dec2)
	} else if strings.Contains(raw, "clientip=") {
		text = raw
	}
	for _, part := range strings.Split(text, ", ") {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "clientip":
			info.ClientIP = kv[1]
		case "clientmac":
			info.ClientMAC = strings.ToUpper(kv[1])
		case "gatewayname":
			info.Gateway = kv[1]
		case "gatewayaddress":
			info.GatewayIP = kv[1]
		case "gatewayurl":
			info.GatewayURL = kv[1]
		case "authdir":
			info.AuthDir = kv[1]
		case "originurl":
			info.OriginURL = kv[1]
		case "hid":
			info.HID = kv[1]
		}
	}
	return info
}

// ---------- تذاكر الدخول ----------
// كل GET بيعمل تذكرة مؤقتة (hid + mac + ip + صلاحية دقيقة). الـ POST مبيتقبلش
// غير بتذكرة من التذاكر اللي إحنا أصدرناها، ولازم الـ IP اللي باعت يطابق الـ IP
// اللي في البلوب — كده أي حد يعمل POST مزوّر من بره الشبكة مبيعديش.

type fasTicket struct {
	hid      string
	mac      string
	ip       string
	exp      int64
	attempts int
}

func (s *Server) issueTicket(info fasInfo) string {
	tid := randToken(24)
	s.ticketsMu.Lock()
	defer s.ticketsMu.Unlock()
	if s.tickets == nil {
		s.tickets = map[string]*fasTicket{}
	}
	now := time.Now().Unix()
	for k, t := range s.tickets {
		if t.exp < now || len(s.tickets) > 5000 {
			delete(s.tickets, k)
		}
	}
	s.tickets[tid] = &fasTicket{hid: info.HID, mac: info.ClientMAC, ip: info.ClientIP, exp: now + 300}
	return tid
}

// useTicket: بيتأكد من التذكرة. بيرجع التذكرة لو سليمة، وبيزوّد عدّاد المحاولات.
// التذكرة بتتحرق بعد 10 محاولات غلط أو لما الكود ينجح.
func (s *Server) useTicket(tid string, info fasInfo) (*fasTicket, bool) {
	s.ticketsMu.Lock()
	defer s.ticketsMu.Unlock()
	t, ok := s.tickets[tid]
	if !ok || t == nil {
		return nil, false
	}
	now := time.Now().Unix()
	if t.exp < now {
		delete(s.tickets, tid)
		return nil, false
	}
	if t.mac != info.ClientMAC || t.ip != info.ClientIP || t.hid != info.HID {
		return nil, false
	}
	if t.attempts >= 10 {
		return nil, false
	}
	t.attempts++
	return t, true
}

func (s *Server) burnTicket(tid string) {
	s.ticketsMu.Lock()
	delete(s.tickets, tid)
	s.ticketsMu.Unlock()
}

// lookupNeighborMAC: بيقرأ MAC الجهاز اللي واخد الـ IP ده من جدول الجيران في الراوتر.
// ده اللي بيمنع حد إنه يحط IP بتاعه و MAC جهاز تاني في البلوب.
func lookupNeighborMAC(ip string) (string, error) {
	if ip == "" {
		return "", fmt.Errorf("مفيش IP")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ip", "-4", "neigh", "show", ip).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("ip neigh: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		for i := 0; i+1 < len(f); i++ {
			if f[i] == "lladdr" {
				return strings.ToUpper(f[i+1]), nil
			}
		}
	}
	return "", nil
}

// الجهاز اللي لسه داخل الشبكة ممكن ميبقاش في جدول الجيران لثانية،
// فبنحاول كذا مرة على مدى ~2 ثانية قبل ما نرفض.
var (
	neighAttempts = 5
	neighRetryGap = 400 * time.Millisecond
)

// checkNeighbor: بيرجع nil لو الـ MAC اللي في البلوب هو فعلاً MAC صاحب الـ IP.
func (s *Server) checkNeighbor(info fasInfo) error {
	if s.neigh == nil {
		return nil
	}
	if info.ClientIP == "" || info.ClientMAC == "" {
		return fmt.Errorf("البلوب ناقص IP أو MAC")
	}
	var last error
	for i := 0; i < neighAttempts; i++ {
		mac, err := s.neigh(info.ClientIP)
		switch {
		case err != nil:
			last = err
		case mac == "":
			last = fmt.Errorf("الجهاز لسه مش موجود في جدول الجيران")
		case !strings.EqualFold(mac, info.ClientMAC):
			last = fmt.Errorf("الـ MAC في البلوب مش مطابق لصاحب الـ IP (%s)", mac)
		default:
			return nil
		}
		if i < neighAttempts-1 {
			time.Sleep(neighRetryGap)
		}
	}
	return last
}

func remoteHost(addr string) string {
	if h, _, err := net.SplitHostPort(addr); err == nil {
		return h
	}
	return addr
}

// ---------- الصفحات ----------

// noStore: صفحات البوابة فيها الكود والـblob بتاع الجهاز، فممنوع تتخزن في كاش
// المتصفح ولا في أي بروكسي في النص.
func noStore(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
		hd.Set("Pragma", "no-cache")
		hd.Set("Expires", "0")
		h(w, r)
	}
}

func (s *Server) routesFAS(m *http.ServeMux) {
	m.HandleFunc("GET /{$}", noStore(s.handleFASGet))
	m.HandleFunc("GET /fas", noStore(s.handleFASGet))
	m.HandleFunc("GET /c/{code}", noStore(s.handleQRScan))
	m.HandleFunc("POST /login", noStore(s.handleFASLogin))
	m.HandleFunc("POST /resume", noStore(s.handleFASResume))
	m.HandleFunc("GET /status", noStore(s.handleFASStatus))
	m.HandleFunc("GET /prices", noStore(s.handleFASPrices))
}

// حد بسيط لصفحة الدخول لكل IP: كل GET بيعمل تذكرة، وفلود بيرمي تذاكر عملاء
// تانيين بره الخريطة (سقفها 5000). 30 طلب في الدقيقة لكل IP كفاية لجهاز
// حقيقي (iOS/Android بيعيدوا المحاولة كام مرة) وبيقطع الفلود.
const (
	fasLimitMax    = 30
	fasLimitWindow = 60  // ثانية
	fasHitsMax     = 512 // سقف عدد الـIPs في خريطة الحد
)

// fasRateLimited: بيعدّ الطلبات ويقول هل نتخطى الحد. الـloopback دايمًا مسموح
// (هو الراوتر نفسه).
func (s *Server) fasRateLimited(ip string) bool {
	if ip == "" {
		return false
	}
	if pip := net.ParseIP(ip); pip != nil && pip.IsLoopback() {
		return false
	}
	now := time.Now().Unix()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fasHits == nil {
		s.fasHits = map[string][]int64{}
	}
	keep := s.fasHits[ip][:0]
	for _, t := range s.fasHits[ip] {
		if now-t < fasLimitWindow {
			keep = append(keep, t)
		}
	}
	if len(keep) >= fasLimitMax {
		s.fasHits[ip] = keep
		return true
	}
	s.fasHits[ip] = append(keep, now)
	// الخريطة ماتكبرش: بنشيل اللي خلص شباكه، ولو لسه فوق السقف (IPs كتير في نفس
	// الدقيقة) بنشيل الأقدم آخر طلب لحد ما ترجع للسقف.
	if len(s.fasHits) > fasHitsMax {
		type ipLast struct {
			ip   string
			last int64
		}
		live := make([]ipLast, 0, len(s.fasHits))
		for k, v := range s.fasHits {
			if len(v) == 0 || now-v[len(v)-1] >= fasLimitWindow {
				delete(s.fasHits, k)
				continue
			}
			live = append(live, ipLast{k, v[len(v)-1]})
		}
		if len(s.fasHits) > fasHitsMax {
			sort.Slice(live, func(i, j int) bool { return live[i].last < live[j].last })
			for i := 0; i < len(live) && len(s.fasHits) > fasHitsMax; i++ {
				delete(s.fasHits, live[i].ip)
			}
		}
	}
	return false
}

const fasHead = `<!doctype html><html lang="ar" dir="rtl"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{title}}</title><style>
*{box-sizing:border-box}
body{margin:0;font-family:system-ui,-apple-system,"Segoe UI",Tahoma,sans-serif;background:linear-gradient(160deg,#0f3453,#0b63a8 55%,#12a4b8);min-height:100vh;display:flex;align-items:center;justify-content:center;padding:18px}
.card{background:#fff;border-radius:18px;padding:26px 22px;width:100%;max-width:420px;box-shadow:0 18px 50px rgba(0,0,0,.28)}
h1{font-size:20px;margin:0 0 4px;color:#123}
p.sub{margin:0 0 18px;color:#5b7183;font-size:13.5px}
label{display:block;font-size:13px;color:#41586b;margin-bottom:6px}
input[type=text]{width:100%;padding:14px 12px;font-size:20px;letter-spacing:2px;text-align:center;border:2px solid #cfdae5;border-radius:12px;font-family:ui-monospace,Menlo,Consolas,monospace;text-transform:uppercase}
input[type=text]:focus{outline:none;border-color:#0b63a8}
button{width:100%;margin-top:14px;padding:14px;font-size:16px;font-weight:700;color:#fff;background:#0b63a8;border:0;border-radius:12px}
button:active{background:#08507f}
.err{background:#fdeceb;color:#a12b21;border-radius:10px;padding:10px 12px;font-size:13.5px;margin-bottom:14px}
.ok{background:#e7f8ee;color:#177a45;border-radius:10px;padding:10px 12px;font-size:13.5px;margin-bottom:14px}
.meta{display:flex;justify-content:space-between;font-size:11.5px;color:#8b9dae;margin-top:14px}
.note{font-size:12.5px;color:#5b7183;margin-top:14px;line-height:1.7}
</style></head><body><div class="card">`

func pageEnd() string { return `</div></body></html>` }

// fasPage: بتبني صفحة كاملة من العنوان + نص الرسالة. قبل كده كنا بنعمل
// Fprintf على fasHead وهو فيه %s للعنوان و%s تاني للحقل، فكان العنوان بياخد
// اسم الشبكة والـh1 بياخد %!s(MISSING) — وظهر في v1.0.19-21 في 3 صفحات.
// دلوقتي fasHead مش format string خالص ({{title}})، والاستبدال بـReplace.
func fasPage(net, body string) string {
	head := strings.Replace(fasHead, "{{title}}", html.EscapeString(net), 1)
	body = strings.ReplaceAll(body, "{{net}}", html.EscapeString(net))
	return head + body + pageEnd()
}

func (s *Server) handleFASGet(w http.ResponseWriter, r *http.Request) {
	if s.fasRateLimited(remoteHost(r.RemoteAddr)) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusTooManyRequests)
		// صفحة مسدودة: لينك «جرّب تاني» + refresh تلقائي بعد 30 ثانية، عشان
		// iOS ماعندهوش زرار reload و«Cancel» بيقطع الواي فاي.
		_, _ = w.Write([]byte(fasPage(s.store.Settings().NetName,
			`<meta http-equiv="refresh" content="30">`+
				`<h1>{{net}}</h1><div class="err">طلبات كتير على الصفحة. استنى دقيقة وجرب تاني.</div>`+
				`<button type="button" onclick="location.reload()">جرّب تاني</button>`+
				`<div class="note">الصفحة هتحدّث لوحدها بعد 30 ثانية.</div>`)))
		return
	}
	st := s.store.Settings()
	info := parseFAS(r.URL.Query().Get("fas"))
	info.PortalHost = r.Host
	// زيارة يدوية من غير blob (مثلاً زرار «رجوع للدخول» في صفحة الأسعار/الحالة):
	// نجيب الـMAC من جدول الجيران بتاع الراوتر زي ما بنعمل في /status، بدل ما نوقف الزائر
	// على صفحة «افتح الصفحة من الشبكة» الميتة. ومادام الزيارة دي يدوية (مش تحويل
	// حقيقي من openNDS)، بنوديه لصفحة تسجيل الدخول على طول حتى لو عنده جلسة شغالة —
	// هو ضغط «رجوع للدخول» بنفسه، يعني عايز الفورم مش رسالة «متصل بالفعل».
	manual := info.ClientMAC == ""
	if manual && s.neigh != nil {
		if ip := remoteHost(r.RemoteAddr); ip != "" {
			if mac, err := s.neigh(ip); err == nil && mac != "" {
				info.ClientIP = ip
				info.ClientMAC = mac
			}
		}
	}
	if info.ClientMAC == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(fasPage(st.NetName,
			`<h1>{{net}}</h1><p class="sub">افتح الصفحة من الشبكة بعد ما تتوصل بالواي فاي.</p>`+
				`<button type="button" onclick="location.reload()">جرّب تاني</button>`)))
		return
	}
	// لازم الجهاز اللي بيطلب الصفحة يكون هو صاحب الـ IP في جدول الجيران
	if err := s.checkNeighbor(info); err != nil {
		log.Printf("صفحة دخول مرفوضة (%s / %s): %v", info.ClientIP, info.ClientMAC, err)
		s.renderBlocked(w, st)
		return
	}
	// ?login=1 معناها: صاحب الجهاز عايز فورم الدخول نفسه (يدخل بكارت تاني).
	forceForm := r.URL.Query().Get("login") != ""
	qr := qrCodeFromURL(info.OriginURL)
	if sess, ok := s.store.ActiveSessionByMAC(info.ClientMAC); ok && !forceForm && !s.newCardScan(qr, sess.Code) {
		if info.Raw == "" {
			// زيارة يدوية للعنوان (العميل كتبه بنفسه): نوريه استهلاكه
			// بدل ما نطلّعله فورم دخول وهو أصلاً متصل.
			s.statusPage(w, st, info, sess, sess.Code, "انت متصل ✓", toneOK, s.continueBtn(continueURL(info)))
			return
		}
		// تحويل حقيقي من openNDS والجهاز لسه له جلسة عندنا (reconnect): بنوريه
		// صفحة المتبقي بزر «كمل» ومابنأكدش حاجة لوحدنا — التأكيد التلقائي كان
		// بيخلّي التليفون يقفل صفحة البوابة قبل ما العميل يقرا رصيده.
		if _, live := s.reauthLimits(sess, sess.Code); live {
			s.resumePage(w, st, info, sess, sess.Code)
			return
		}
		// مفيش رصيد باقي: صفحة المتبقي بصفر وزر كارت جديد
		s.lastCardPage(w, st, info, sess)
		return
	}
	// مفيش جلسة شغالة: لو الجهاز كان على كارت لسه فيه رصيد، بنوريه المتبقي بزر
	// «كمل» — الضغط عليه هو اللي بيرجّعه على نفس الكارت من غير كود (/resume).
	if !forceForm {
		if last, ok := s.store.LastSessionByMAC(info.ClientMAC); ok && last.Ended > 0 &&
			time.Now().Unix()-last.Ended < lastCardWindowSec && !s.newCardScan(qr, last.Code) {
			// كارت اتمسح من عندنا: مفيش صفحة نوريها، فورم الدخول تحت
			if c, p, ok := s.cardProfile(last.Code); ok {
				switch cardStatus(c, p, time.Now().Unix()) {
				case "used", "expired", "disabled":
					// مفيش رصيد نأكده: صفحة المتبقي بصفر وزر إدخال كارت
					s.lastCardPage(w, st, info, last)
					return
				}
				s.resumePage(w, st, info, nil, last.Code)
				return
			}
		}
	}
	page := s.portalLogin(st, info, s.issueTicket(info), "")
	if !forceForm {
		page = autoSubmitQR(page, qr)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(page))
}

// cardProfile: الكارت وبروفايله، أو false لو واحد فيهم اتمسح. Card بترجع nil
// للكارت الممسوح، فقراية ProfileID منه من غير فحص كانت بتوقّع الصفحة.
func (s *Server) cardProfile(code string) (*Card, Profile, bool) {
	c, ok := s.store.Card(code)
	if !ok {
		return nil, Profile{}, false
	}
	p, ok := s.store.Profile(c.ProfileID)
	return c, p, ok
}

// handleQRScan: GET /c/CODE — الـQR المطبوع بيفتح البوابة على طول (بورت FAS).
// openNDS مابيحوّلش الروابط اللي عنوانها عنوان الراوتر نفسه (بيرد 404)، فالـQR
// على بورت 80 مابيوصلش هنا. بنجيب الجهاز من جدول الجيران ونبني نفس البلوب
// الخام اللي /fas بيفهمه، والرابط الأصلي فيه الكود، ونكمّل من نفس الصفحة.
func (s *Server) handleQRScan(w http.ResponseWriter, r *http.Request) {
	code := qrCodeFromURL("http://" + r.Host + r.URL.Path)
	// التحويل دايمًا لبورت البوابة نفسه: الكروت القديمة الـQR فيها من غير بورت،
	// ولو كمّلنا على 80 الصفحات اللي بعد الدخول هتروح لصفحة الراوتر.
	base := "http://" + r.Host
	if a, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr); ok {
		base = "http://" + a.String()
	}
	ip, mac := remoteHost(r.RemoteAddr), ""
	if s.neigh != nil && ip != "" {
		if m, err := s.neigh(ip); err == nil {
			mac = m
		}
	}
	if code == "" || mac == "" {
		http.Redirect(w, r, base+"/fas", http.StatusFound)
		return
	}
	// متصل فعلاً وكارته شغال: صفحة رصيده، مش «كمل»
	if sess, ok := s.store.ActiveSessionByMAC(mac); ok && sess.ReconnectAt == 0 && !s.newCardScan(code, sess.Code) {
		http.Redirect(w, r, base+"/status", http.StatusFound)
		return
	}
	raw := formRaw(fasInfo{ClientIP: ip, ClientMAC: mac}) + ", originurl=" + base + "/c/" + code
	http.Redirect(w, r, base+"/fas?fas="+url.QueryEscape(raw), http.StatusFound)
}

// newCardScan: الجهاز كان على كارت خلصان ومسح QR كارت تاني — بنعدّي صفحة
// الكارت القديم ونروح لفورم الدخول، والـQR بيتبعت لوحده. لو القديم لسه فيه
// رصيد (أو متوقف) صفحته بتفضل زي ما هي، عشان مايسيبش رصيده من غير ما يعرف.
func (s *Server) newCardScan(qr, oldCode string) bool {
	if qr == "" || normalizeCode(qr) == normalizeCode(oldCode) {
		return false
	}
	c, p, ok := s.cardProfile(oldCode)
	if !ok {
		return false
	}
	status := cardStatus(c, p, time.Now().Unix())
	return status == "used" || status == "expired"
}

func (s *Server) renderBlocked(w http.ResponseWriter, st Settings) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	_, _ = w.Write([]byte(fasPage(st.NetName,
		`<h1>{{net}}</h1><div class="err">الصفحة دي لازم تتفتح من الجهاز نفسه بعد ما تتوصل بالواي فاي. اقفل الصفحة وافتحها تاني.</div>`+
			`<button type="button" onclick="location.reload()">جرّب تاني</button>`)))
}

func (s *Server) renderForm(w http.ResponseWriter, st Settings, info fasInfo, tid, errMsg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(s.portalLogin(st, info, tid, errMsg)))
}

// safeRedir: href للـ originurl بس لو http/https. أي scheme تاني (javascript:, data:)
// بيترجع لصفحة الفحص الافتراضية.
func safeRedir(raw string) string {
	if raw == "" {
		return "http://connectivitycheck.gstatic.com/generate_204"
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "http://connectivitycheck.gstatic.com/generate_204"
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "http://connectivitycheck.gstatic.com/generate_204"
	}
	return raw
}

// rhid: الـ hash اللي openNDS بيستناه في fas_secure_enabled=1
func (s *Server) rhid(hid string) string {
	if s.faskey == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(hid + s.faskey))
	return hex.EncodeToString(sum[:])
}

// defaultAuthDir: قيمة authdir الافتراضية في openNDS (DEFAULT_AUTHDIR في conf.h).
// openNDS 11 مع fas_secure_enabled=1 مش بيبعت authdir في البلوب خالص،
// فالاعتماد على وجوده معناه إن التحويل مش بيحصل والمسار الأساسي بيقع على ndsctl.
const defaultAuthDir = "opennds_auth"

// gatewayHost: gatewayaddress جاي "ip:port"؛ لو مش موجود بناخد المضيف من gatewayurl.
func gatewayHost(info fasInfo) string {
	gw := strings.TrimSpace(info.GatewayIP)
	if gw == "" && info.GatewayURL != "" {
		u := info.GatewayURL
		u = strings.TrimPrefix(u, "https://")
		u = strings.TrimPrefix(u, "http://")
		if i := strings.IndexByte(u, '/'); i >= 0 {
			u = u[:i]
		}
		gw = u
	}
	gw = strings.TrimPrefix(gw, "https://")
	gw = strings.TrimPrefix(gw, "http://")
	if i := strings.IndexByte(gw, '/'); i >= 0 {
		gw = gw[:i]
	}
	return gw
}

// encodeCustom: openNDS بياخد custom من الـ query وبيعمل عليه url-encode قبل ما
// يديه لـ BinAuth. كنا بنبعته base64url زي أمثلة openNDS الرسمية، لكن فك
// الـbase64 في binauth.sh بينده الأمر الخارجي "base64 -d"، ومش كل صورة
// OpenWrt فيها الأمر ده مثبّت (مفيش busybox applet ليه ولا openssl) — فلو
// مش موجود، الفك بيفشل بصمت وbinauth.sh مبيلاقيش hc1 يطبّق منه الحدود،
// فالعميل بيتوثّق من غير أي rate limit أو quota. بنبعته خام (url-encoded
// بس) عشان نتجنب الاعتماد على أمر برّه ممكن ميكونش موجود على الراوتر.
func encodeCustom(custom string) string {
	return custom
}

// ndsAuthURL: عنوان openNDS اللي بيأكد الجلسة بنفسه (fas_secure_enabled=1)
func ndsAuthURL(info fasInfo, rhid, redir, custom string) string {
	gw := gatewayHost(info)
	if rhid == "" || gw == "" {
		return ""
	}
	dir := info.AuthDir
	if dir == "" {
		dir = defaultAuthDir
	}
	if !strings.HasPrefix(dir, "/") {
		dir = "/" + dir
	}
	dir = strings.TrimSuffix(dir, "/")
	return "http://" + gw + dir + "/?tok=" + url.QueryEscape(rhid) +
		"&redir=" + url.QueryEscape(redir) + "&custom=" + url.QueryEscape(encodeCustom(custom))
}

// statusLandingURL: الصفحة اللي openNDS بيرجّع العميل عليها بعد ما يأكد
// الجلسة. قبل كده كان بيرجّعه على الصفحة اللي كان بيحاول يفتحها، فصفحة المتبقي
// كانت بتلمع ثانية وتختفي. دلوقتي أي توثيق بيوصل لصفحة الحالة: المتبقي
// (جيجا/أيام/وقت) + «انت متصل» + زر «كمّل التصفح» للصفحة الأصلية.
func statusLandingURL(info fasInfo, goURL string) string {
	host := strings.TrimSpace(info.PortalHost)
	if host == "" {
		return ""
	}
	u := "http://" + host + "/status?ok=1"
	if goURL != "" {
		u += "&go=" + url.QueryEscape(goURL)
	}
	return u
}

// probeMarks: عناوين فحص الاتصال اللي التليفون بيطلبها لوحده. مالهاش لازمة
// كـ«كمّل التصفح» — بتفتح صفحة فاضية.
var probeMarks = []string{
	"connectivitycheck", "generate_204", "captive.apple.com",
	"msftconnecttest", "msftncsi", "detectportal", "captiveportal",
}

// continueURL: الصفحة اللي العميل كان بيحاول يفتحها (لو ليها لازمة).
func continueURL(info fasInfo) string {
	raw := strings.TrimSpace(info.OriginURL)
	if raw == "" || qrCodeFromURL(raw) != "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	low := strings.ToLower(raw)
	for _, m := range probeMarks {
		if strings.Contains(low, m) {
			return ""
		}
	}
	return raw
}

// safeGoParam: نفس الحماية لكن لبارامتر جاي في الرابط (مش blob موثوق).
func safeGoParam(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return raw
}

// continueBtn: زر «كمّل التصفح» لصفحة الحالة. مفيش زر لو مفيش صفحة أصلية.
func (s *Server) continueBtn(goURL string) string {
	if goURL == "" {
		return ""
	}
	return `<button type="button" class="btn" onclick="location.href='` +
		html.EscapeString(goURL) + `'">كمّل التصفح</button>`
}

// reauth: حدود إعادة تأكيد جلسة قديمة (reconnect)
type reauth struct {
	custom string
	secs   int64
	upKB   int64
	dnKB   int64
}

func (r reauth) sessionMin() int {
	if r.secs <= 0 {
		return 0
	}
	m := int(r.secs / 60)
	if r.secs%60 != 0 {
		m++
	}
	return m
}

// reauthLimits: حدود إعادة التأكيد بالباقي من الكارت، مش بالرصيد الأصلي —
// عشان reconnect مايفتحش للعميل داتا زيادة. live=false معناها الرصيد خلص:
// مفيش إعادة تأكيد، واللي بيظهر صفحة الصفر وزر كارت جديد.
func (s *Server) reauthLimits(sess *Session, code string) (reauth, bool) {
	c, ok := s.store.Card(code)
	if !ok {
		return reauth{}, false
	}
	p, ok := s.store.Profile(c.ProfileID)
	if !ok {
		return reauth{}, false
	}
	if cardStatus(c, p, time.Now().Unix()) == "expired" {
		return reauth{}, false // أيامه خلصت حتى لو لسه فيه ميجات
	}
	leftB := remainBytes(c, p) // -1 = بدون حد
	leftS := remainSec(c, p)   // -1 = بدون حد
	if leftB == 0 || leftS == 0 {
		return reauth{}, false
	}
	dnKB := int64(0)
	if leftB > 0 {
		dnKB = leftB / 1024
	}
	secs := int64(0)
	if leftS > 0 {
		secs = leftS
	}
	upKB := sess.QuotaUpKB
	if upKB < 0 {
		upKB = 0
	}
	return reauth{
		custom: fmt.Sprintf("hc1|%s|%d|%d|%d|%d|%d", code, sess.RateUp, sess.RateDown, upKB, dnKB, secs),
		secs:   secs,
		upKB:   upKB,
		dnKB:   dnKB,
	}, true
}

// redirectToNDS: تحويل HTTP مباشر لرابط توثيق openNDS، من غير صفحة في النص.
// صفحة «بنكمّل الاتصال… / كمّل التصفح» اللي كانت هنا كانت بتظهر للعميل كضغطة
// زيادة. الرابط نفسه زي ما هو، فالتوثيق في openNDS ما اتغيّرش. الجسم مجرد رابط
// احتياطي لو عميل HTTP مابيتبعش التحويل.
func (s *Server) redirectToNDS(w http.ResponseWriter, authURL string) {
	w.Header().Set("Location", authURL)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusFound)
	_, _ = w.Write([]byte(`<a href="` + html.EscapeString(authURL) + `">` + html.EscapeString(authURL) + `</a>`))
}

// resumeCard: بيفتح جلسة جديدة لنفس الجهاز على نفس الكارت من غير كود — بالباقي
// من الكارت (LoginCard بيحسب الحدود من remainSec/remainBytes)، وبنفس قواعد
// الكارت (متوقف/خلص/جهاز تاني/عدد الأجهزة).
func (s *Server) resumeCard(info fasInfo, last *Session) (*Session, error) {
	s.closeRotatedMAC(last.Code, info)
	sess, err := s.store.LoginCard(last.Code, info.ClientMAC, info.ClientIP, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	return &sess, nil
}

// closeRotatedMAC: التليفون اللي غيّر الـMAC العشوائي بتاعه بيسيب وراه جلسة
// مفتوحة على نفس الكارت ونفس الـIP بالـMAC القديم، فالكارت يبان مستخدم على جهاز
// تاني. بنقفلها بس لو الـMAC القديم مش متصل في openNDS، ولو ماقدرناش نقرا
// القايمة مابنقفلش حاجة. ده سجل عندنا بس: مابنقطعش أي جهاز.
func (s *Server) closeRotatedMAC(code string, info fasInfo) {
	if info.ClientIP == "" {
		return
	}
	var stale []Session
	for _, ss := range s.store.ActiveSessions() {
		if normalizeCode(ss.Code) == normalizeCode(code) && ss.IP == info.ClientIP &&
			!strings.EqualFold(ss.MAC, info.ClientMAC) {
			stale = append(stale, ss)
		}
	}
	if len(stale) == 0 {
		return
	}
	clients, err := s.nds.Clients()
	if err != nil {
		log.Printf("كارت %s: مش قادر أقرا المتصلين، سايب جلسة الـMAC القديم: %v", code, err)
		return
	}
	live := map[string]bool{}
	for mac, c := range clients {
		if ndsConnected(c) {
			live[upperMAC(mac)] = true
		}
	}
	for _, ss := range stale {
		if live[upperMAC(ss.MAC)] {
			continue
		}
		s.store.CloseSession(ss.ID, time.Now().Unix())
		log.Printf("كارت %s: الجهاز غيّر الـMAC من %s إلى %s (نفس الـIP %s) — قفلت الجلسة القديمة",
			ss.Code, ss.MAC, info.ClientMAC, info.ClientIP)
	}
}

// loginHref: رابط فورم الدخول (?login=1) ومعاه البلوب بتاع openNDS. من غير
// البلوب كان حقل fas في الفورم بيطلع فاضي و/login بيرفض بـ«افتح الصفحة من
// الشبكة الأول». الناتج آمن جوه onclick='...' (QueryEscape + HTML escape).
func loginHref(raw string) string {
	u := "/fas?login=1"
	if raw != "" {
		u += "&fas=" + url.QueryEscape(raw)
	}
	return html.EscapeString(u)
}

// pricesHref: رابط صفحة الأسعار بنفس البلوب، عشان «رجوع للدخول» يرجع بيه.
func pricesHref(raw string) string {
	u := "/prices"
	if raw != "" {
		u += "?fas=" + url.QueryEscape(raw)
	}
	return html.EscapeString(u)
}

// formRaw: قيمة حقل fas في فورم الدخول. لو الصفحة اتفتحت من غير بلوب (زرار من
// /status أو /prices أو قالب محفوظ فيه الرابط القديم) والـMAC/IP جايين من جدول
// جيران الراوتر، بنبني بلوب خام (المستوى 0) بيهم. /login بيتحقق من نفس الحاجات:
// IP الطلب = IP البلوب، والـMAC هو صاحب الـIP في جدول الجيران، وتذكرة الجهاز.
func formRaw(info fasInfo) string {
	if info.Raw != "" || info.ClientMAC == "" || info.ClientIP == "" {
		return info.Raw
	}
	return "clientip=" + info.ClientIP + ", clientmac=" + info.ClientMAC
}

// resumeMsg: الرسالة فوق زر «كمل» في صفحة المتبقي قبل الاتصال.
const resumeMsg = "اضغط «كمل» عشان تتصل"

// cardDoneMsg: لما العميل يضغط «كمل» والكارت مفيهوش رصيد أو مدته خلصت.
const cardDoneMsg = "الكارت خلصان"

// resumeBtn: زر «كمل» — فورم POST لـ /resume بنفس البلوب وتذكرة جديدة مربوطة
// بالجهاز. نفس شكل زرار «اتصل» في صفحة الدخول (class="btn").
func (s *Server) resumeBtn(info fasInfo) string {
	return `<form method="post" action="/resume" autocomplete="off">` +
		`<input type="hidden" name="fas" value="` + html.EscapeString(info.Raw) + `">` +
		`<input type="hidden" name="t" value="` + html.EscapeString(s.issueTicket(info)) + `">` +
		`<button class="btn" type="submit">كمل</button></form>`
}

// resumePage: صفحة المتبقي قبل الاتصال: الرصيد + زر «كمل». مفيش أي تأكيد ولا
// تايمر بيوصّل العميل لوحده. بنعلّم إن الجهاز ده شاف البوابة، عشان
// reauthPending مايأكدهوش من ورا ظهره (ده للأجهزة اللي مالهاش متصفح بس).
func (s *Server) resumePage(w http.ResponseWriter, st Settings, info fasInfo, sess *Session, code string) {
	s.notePortalSeen(info.ClientMAC)
	s.statusPage(w, st, info, sess, code, resumeMsg, toneNote, s.resumeBtn(info))
}

// notePortalSeen: الجهاز فتح صفحة البوابة بنفسه (فيه متصفح).
func (s *Server) notePortalSeen(mac string) {
	mac = upperMAC(mac)
	if mac == "" {
		return
	}
	s.pendingMu.Lock()
	if s.portalSeen == nil {
		s.portalSeen = map[string]int64{}
	}
	s.portalSeen[mac] = time.Now().Unix()
	s.pendingMu.Unlock()
}

// cardDone: الكارت مفيهوش رصيد أو مدته خلصت وقت ما العميل ضغط «كمل»:
// «الكارت خلصان» وصفحة إدخال الكارت.
func (s *Server) cardDone(w http.ResponseWriter, st Settings, info fasInfo) {
	s.renderForm(w, st, info, s.issueTicket(info), cardDoneMsg)
}

// handleFASResume: POST /resume — العميل ضغط «كمل» في صفحة المتبقي. هنا بس
// بنأكد الجلسة، بنفس طريقة التأكيد اللي كانت بتحصل تلقائي، وبعدها صفحة «متصل».
func (s *Server) handleFASResume(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", 400)
		return
	}
	st := s.store.Settings()
	info := parseFAS(r.PostFormValue("fas"))
	info.PortalHost = r.Host
	tid := r.PostFormValue("t")
	if info.ClientMAC == "" || info.ClientIP == "" {
		s.renderForm(w, st, info, "", "افتح الصفحة من الشبكة الأول")
		return
	}
	// نفس حماية /login: الطلب من نفس الـIP اللي في البلوب، والـMAC صاحب الـIP
	// فعلاً، ومعاه تذكرة أصدرناها للجهاز ده.
	if host := remoteHost(r.RemoteAddr); host != "" && host != info.ClientIP {
		log.Printf("«كمل» مرفوض: الطلب من %s والبلوب بيقول %s", host, info.ClientIP)
		http.Error(w, "طلب غير صالح", 403)
		return
	}
	if err := s.checkNeighbor(info); err != nil {
		log.Printf("«كمل» مرفوض (%s / %s): %v", info.ClientIP, info.ClientMAC, err)
		s.renderBlocked(w, st)
		return
	}
	if _, ok := s.useTicket(tid, info); !ok {
		// التذكرة قدمت (الصفحة فضلت مفتوحة كتير): نفس الصفحة بزر جديد
		s.resumeStale(w, st, info)
		return
	}
	s.burnTicket(tid)
	now := time.Now().Unix()

	sess, active := s.store.ActiveSessionByMAC(info.ClientMAC)
	if !active {
		last, ok := s.store.LastSessionByMAC(info.ClientMAC)
		if !ok || last.Ended == 0 || now-last.Ended >= lastCardWindowSec {
			s.renderForm(w, st, info, s.issueTicket(info), "")
			return
		}
		c, p, ok := s.cardProfile(last.Code)
		if !ok {
			s.renderForm(w, st, info, s.issueTicket(info), "")
			return
		}
		switch cardStatus(c, p, now) {
		case "used", "expired":
			s.cardDone(w, st, info)
			return
		case "disabled":
			s.renderForm(w, st, info, s.issueTicket(info), "الكارت متوقف — كلّم صاحب الشبكة")
			return
		}
		ns, err := s.resumeCard(info, last)
		if err != nil {
			// مثلاً الكارت مفتوح على جهاز تاني: صفحة الدخول بالسبب
			s.renderForm(w, st, info, s.issueTicket(info), err.Error())
			return
		}
		sess = ns
	}
	lim, live := s.reauthLimits(sess, sess.Code)
	if !live {
		s.cardDone(w, st, info)
		return
	}
	s.store.ClearReconnect(sess.ID)
	if landing := statusLandingURL(info, continueURL(info)); landing != "" {
		if authURL := ndsAuthURL(info, s.rhid(info.HID), landing, lim.custom); authURL != "" {
			log.Printf("«كمل» %s (كارت %s) — بنأكد بالباقي", info.ClientMAC, sess.Code)
			s.redirectToNDS(w, authURL)
			return
		}
	}
	// إصدارات openNDS اللي مش بتقبل التحويل: ndsctl
	if err := s.nds.Auth(sess.MAC, lim.sessionMin(), sess.RateUp, sess.RateDown,
		lim.upKB, lim.dnKB, lim.custom); err != nil {
		log.Printf("«كمل» %s عبر ndsctl: %v", info.ClientMAC, err)
		s.resumeStale(w, st, info)
		return
	}
	log.Printf("«كمل» %s (كارت %s) عبر ndsctl", info.ClientMAC, sess.Code)
	s.statusPage(w, st, info, sess, sess.Code, "انت متصل ✓ — الكارت "+sess.Code,
		toneOK, s.continueBtn(continueURL(info)))
}

// resumeStale: نرجّع صفحة المتبقي بزر «كمل» جديد بدل صفحة خطأ.
func (s *Server) resumeStale(w http.ResponseWriter, st Settings, info fasInfo) {
	if sess, ok := s.store.ActiveSessionByMAC(info.ClientMAC); ok {
		s.resumePage(w, st, info, sess, sess.Code)
		return
	}
	if last, ok := s.store.LastSessionByMAC(info.ClientMAC); ok && last.Ended > 0 {
		s.resumePage(w, st, info, nil, last.Code)
		return
	}
	s.renderForm(w, st, info, s.issueTicket(info), "")
}

// lastCardWindowSec: قد إيه بعد ما تقفل الجلسة نفضل نوري صاحبها المتبقي بدل
// فورم الدخول. الكارت اللي خلص بيتعرض بصفر وزر «إدخال كارت جديد».
const lastCardWindowSec = 12 * 3600

// lastCardPage: صفحة المتبقي لجهاز مش متصل دلوقتي (كارت خلص / جلسة اتقفلت).
func (s *Server) lastCardPage(w http.ResponseWriter, st Settings, info fasInfo, sess *Session) {
	c, ok := s.store.Card(sess.Code)
	if !ok {
		s.renderForm(w, st, info, s.issueTicket(info), "")
		return
	}
	p, _ := s.store.Profile(c.ProfileID)
	now := time.Now().Unix()
	msg, tone := "الجلسة اتقفلت — تقدر تدخل تاني بنفس الكارت", toneNote
	switch cardStatus(c, p, now) {
	case "used":
		msg, tone = "الكارت خلص — المتبقي صفر", toneBad
	case "expired":
		msg, tone = "مدة الكارت خلصت — المتبقي صفر", toneBad
	case "disabled":
		msg, tone = "الكارت متوقف — كلّم صاحب الشبكة", toneBad
	}
	// نفس كارت الجهاز بيرجع لوحده من غير كود، فالزرار ده لكارت جديد بس.
	extra := `<button type="button" class="btn" onclick="location.href='` + loginHref(info.Raw) + `'">إدخال كارت جديد</button>`
	s.statusPage(w, st, info, nil, c.Code, msg, tone, extra)
}

// ---------- حد المحاولات: الغلط بس ----------

func (s *Server) tooManyFailures(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.attempts == nil {
		s.attempts = map[string][]int64{}
	}
	now := time.Now().Unix()
	keep := s.attempts[ip][:0]
	for _, t := range s.attempts[ip] {
		if now-t < 600 {
			keep = append(keep, t)
		}
	}
	s.attempts[ip] = keep
	return len(keep) >= 10
}

func (s *Server) noteFailure(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.attempts == nil {
		s.attempts = map[string][]int64{}
	}
	s.attempts[ip] = append(s.attempts[ip], time.Now().Unix())
}

func (s *Server) clearFailures(ip string) {
	s.mu.Lock()
	delete(s.attempts, ip)
	s.mu.Unlock()
}

// customField: البيانات اللي بتوصل BinAuth مع الجلسة
// customField: البيانات اللي بتروح لـ BinAuth مع الجلسة.
// الترتيب: الكود، الرفع، التحميل، quota الرفع، quota التحميل، مدة الجلسة **بالثواني**.
//
// الوحدة بالثواني مش بالدقايق: المسار اللي بيشتغل فعلاً في openNDS 11 مع FAS
// هو do_binauth في http_microhttpd.c (سطر 627 و695-712)، بياخد الرقم زي ما هو
// ويحطه في client->session_end = session_start + seconds. مسار الضرب في 60
// (auth.c سطر 480) بيقرا من ملف cid بتاع ThemeSpec، وإحنا مش بنستخدم ThemeSpec
// فمفيش cidfile أصلاً. التفاصيل والمراجع في docs/INSTALL-AR.md.
func customField(sess Session, code string) string {
	secs := sess.LimitSec
	if secs < 0 {
		secs = 0
	}
	return fmt.Sprintf("hc1|%s|%d|%d|%d|%d|%d", code, sess.RateUp, sess.RateDown,
		sess.QuotaUpKB, sess.QuotaDnKB, secs)
}

func (s *Server) handleFASLogin(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", 400)
		return
	}
	st := s.store.Settings()
	info := parseFAS(r.PostFormValue("fas"))
	info.PortalHost = r.Host
	code := strings.TrimSpace(r.PostFormValue("code"))
	if len(code) > 24 {
		code = code[:24] // حد للطول قبل أي معالجة
	}
	tid := r.PostFormValue("t")
	if info.ClientMAC == "" || info.ClientIP == "" {
		s.renderForm(w, st, info, "", "افتح الصفحة من الشبكة الأول")
		return
	}
	// P0-1: الـ POST لازم ييجي من نفس الـ IP اللي في البلوب
	if host := remoteHost(r.RemoteAddr); host != "" && host != info.ClientIP {
		log.Printf("محاولة دخول مرفوضة: الطلب من %s والبلوب بيقول %s", host, info.ClientIP)
		http.Error(w, "طلب غير صالح", 403)
		return
	}
	// P0-1: الـ MAC لازم يكون MAC صاحب الـ IP فعلاً في جدول جيران الراوتر
	if err := s.checkNeighbor(info); err != nil {
		log.Printf("دخول مرفوض (%s / %s): %v", info.ClientIP, info.ClientMAC, err)
		s.noteFailure(info.ClientIP)
		s.renderBlocked(w, st)
		return
	}
	// P0-1: ولازم يكون معاه تذكرة أصدرناها إحنا في GET
	if _, ok := s.useTicket(tid, info); !ok {
		log.Printf("محاولة دخول من غير تذكرة صالحة من %s", info.ClientIP)
		s.noteFailure(info.ClientIP)
		http.Error(w, "الصفحة قديمة، حدّثها وجرب تاني", 403)
		return
	}
	if code == "" {
		s.renderForm(w, st, info, tid, "اكتب الكود الأول")
		return
	}
	if s.tooManyFailures(info.ClientIP) {
		s.renderForm(w, st, info, tid, "محاولات كتير غلط، استنى ١٠ دقايق وجرب تاني")
		return
	}
	now := time.Now().Unix()
	sess, err := s.store.LoginCard(code, info.ClientMAC, info.ClientIP, now)
	if err != nil {
		// بس الكود الغلط بيتحسب. كارت خلص أو متوقف أو على جهاز تاني مش محاولة تخمين.
		if errors.Is(err, ErrBadCode) {
			s.noteFailure(info.ClientIP)
		}
		s.renderForm(w, st, info, tid, err.Error())
		return
	}
	s.clearFailures(info.ClientIP)
	s.burnTicket(tid)

	sessionMin := int(sess.LimitSec / 60)
	if sess.LimitSec > 0 && sess.LimitSec%60 != 0 {
		sessionMin++
	}
	// الحدود بقت من الجلسة نفسها: السرعة والداتا مقسومة على أجهزة الكارت،
	// وفيه quota للرفع والتحميل ومش بنبعت صفر لكارت لسه فيه داتا.
	custom := customField(sess, sess.Code)
	rhid := s.rhid(info.HID)
	// بعد ما openNDS يأكد الجلسة، العميل بيهبط على صفحة المتبقي مش على الصفحة
	// اللي كان بيحاول يفتحها (كانت بتلمع ثانية وتختفي).
	redir := statusLandingURL(info, continueURL(info))
	if redir == "" {
		redir = safeRedir(info.OriginURL)
	}
	// الطريقة الأساسية: نرجّع الـ rhid لـ openNDS وهو اللي يوثّق الجهاز بنفسه،
	// والحدود بتروح له في custom و BinAuth بيطبّقها.
	if authURL := ndsAuthURL(info, rhid, redir, custom); authURL != "" {
		c, _ := s.store.Card(sess.Code)
		p, _ := s.store.Profile(c.ProfileID)
		log.Printf("اتصل %s بالكارت %s (باقة %s) عبر openNDS", info.ClientMAC, sess.Code, p.Name)
		s.redirectToNDS(w, authURL)
		return
	}
	// احتياطي: إصدارات openNDS اللي مش بتقبل الـ redirect
	if err := s.nds.Auth(info.ClientMAC, sessionMin, sess.RateUp, sess.RateDown, sess.QuotaUpKB, sess.QuotaDnKB, custom); err != nil {
		log.Printf("auth %s: %v", info.ClientMAC, err)
		s.store.CloseSession(sess.ID, now)
		s.renderForm(w, st, info, s.issueTicket(info), "مش قادر أفتح الإنترنت دلوقتي، جرب تاني")
		return
	}
	c, _ := s.store.Card(sess.Code)
	p, _ := s.store.Profile(c.ProfileID)
	log.Printf("اتصل %s بالكارت %s (باقة %s) عبر ndsctl", info.ClientMAC, sess.Code, p.Name)
	s.statusPage(w, st, info, &sess, sess.Code, "انت متصل ✓ — الكارت "+sess.Code, toneOK, s.continueBtn(continueURL(info)))
}

// humanBytes: بيانات الكارت. الجيجا = 1000 ميجا، زي ما البروفايل متكتب
// (5000 ميجا = «5 جيجا» مش «4.88 جيجا»).
func humanBytes(b int64) string {
	if b < 0 {
		return "بدون حد"
	}
	const mb = 1024 * 1024
	if b >= 1000*mb {
		return strconv.FormatFloat(math.Round(float64(b)/(1000*mb)*100)/100, 'f', -1, 64) + " جيجا"
	}
	return strconv.FormatFloat(float64(b)/mb, 'f', 0, 64) + " ميجا"
}

func humanDur(sec int64) string {
	if sec < 0 {
		return "بدون حد"
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	if h > 0 && m == 0 {
		return fmt.Sprintf("%d ساعة", h) // «24 ساعة» مش «24 ساعة و0 دقيقة»
	}
	if h > 0 {
		return fmt.Sprintf("%d ساعة و%d دقيقة", h, m)
	}
	return fmt.Sprintf("%d دقيقة", m)
}
