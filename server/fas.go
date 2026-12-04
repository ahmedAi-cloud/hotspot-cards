package main

import (
	"encoding/base64"
	"fmt"
	"html"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type fasInfo struct {
	ClientIP  string
	ClientMAC string
	Gateway   string
	OriginURL string
	HID       string
	Raw       string
}

func parseFAS(raw string) fasInfo {
	info := fasInfo{Raw: raw}
	s := strings.ReplaceAll(raw, " ", "+")
	dec, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		if dec2, err2 := base64.RawStdEncoding.DecodeString(s); err2 == nil {
			dec = dec2
		} else {
			return info
		}
	}
	for _, part := range strings.Split(string(dec), ", ") {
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
		case "originurl":
			info.OriginURL = kv[1]
		case "hid":
			info.HID = kv[1]
		}
	}
	return info
}

func (s *Server) routesFAS(m *http.ServeMux) {
	m.HandleFunc("GET /{$}", s.handleFASGet)
	m.HandleFunc("GET /fas", s.handleFASGet)
	m.HandleFunc("POST /login", s.handleFASLogin)
}

const fasHead = `<!doctype html><html lang="ar" dir="rtl"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>%s</title><style>
*{box-sizing:border-box}
body{margin:0;font-family:system-ui,-apple-system,"Segoe UI",Tahoma,sans-serif;background:linear-gradient(160deg,#0f3453,#0b63a8 55%%,#12a4b8);min-height:100vh;display:flex;align-items:center;justify-content:center;padding:18px}
.card{background:#fff;border-radius:18px;padding:26px 22px;width:100%%;max-width:420px;box-shadow:0 18px 50px rgba(0,0,0,.28)}
h1{font-size:20px;margin:0 0 4px;color:#123}
p.sub{margin:0 0 18px;color:#5b7183;font-size:13.5px}
label{display:block;font-size:13px;color:#41586b;margin-bottom:6px}
input[type=text]{width:100%%;padding:14px 12px;font-size:20px;letter-spacing:2px;text-align:center;border:2px solid #cfdae5;border-radius:12px;font-family:ui-monospace,Menlo,Consolas,monospace;text-transform:uppercase}
input[type=text]:focus{outline:none;border-color:#0b63a8}
button{width:100%%;margin-top:14px;padding:14px;font-size:16px;font-weight:700;color:#fff;background:#0b63a8;border:0;border-radius:12px}
button:active{background:#08507f}
.err{background:#fdeceb;color:#a12b21;border-radius:10px;padding:10px 12px;font-size:13.5px;margin-bottom:14px}
.ok{background:#e7f8ee;color:#177a45;border-radius:10px;padding:10px 12px;font-size:13.5px;margin-bottom:14px}
.meta{display:flex;justify-content:space-between;font-size:11.5px;color:#8b9dae;margin-top:14px}
.note{font-size:12.5px;color:#5b7183;margin-top:14px;line-height:1.7}
</style></head><body><div class="card">`

func pageEnd() string { return `</div></body></html>` }

func (s *Server) handleFASGet(w http.ResponseWriter, r *http.Request) {
	st := s.store.Settings()
	raw := r.URL.Query().Get("fas")
	info := parseFAS(raw)
	if info.ClientMAC == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, fasHead+"<h1>%s</h1><p class=\"sub\">افتح الصفحة من الشبكة بعد ما تتوصل بالواي فاي.</p>"+pageEnd(),
			html.EscapeString(st.NetName))
		return
	}
	if sess, ok := s.store.ActiveSessionByMAC(info.ClientMAC); ok {
		s.renderDone(w, st, info, sess.Code, "انت متصل بالفعل بالكارت "+sess.Code)
		return
	}
	s.renderForm(w, st, info, "")
}

func (s *Server) renderForm(w http.ResponseWriter, st Settings, info fasInfo, errMsg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	var b strings.Builder
	fmt.Fprintf(&b, fasHead, html.EscapeString(st.NetName))
	fmt.Fprintf(&b, "<h1>%s</h1><p class=\"sub\">اكتب كود الكارت اللي معاك واتصل بالإنترنت</p>", html.EscapeString(st.NetName))
	if errMsg != "" {
		fmt.Fprintf(&b, "<div class=\"err\">%s</div>", html.EscapeString(errMsg))
	}
	fmt.Fprintf(&b, `<form method="post" action="/login" autocomplete="off">
<input type="hidden" name="fas" value="%s">
<label>كود الكارت</label>
<input type="text" name="code" inputmode="text" autocapitalize="characters" autocomplete="off" autofocus placeholder="XXXX-XXXX" maxlength="20">
<button type="submit">اتصل</button></form>`, html.EscapeString(info.Raw))
	if st.Note != "" {
		fmt.Fprintf(&b, "<div class=\"note\">%s</div>", html.EscapeString(st.Note))
	}
	if st.Phone != "" {
		fmt.Fprintf(&b, "<div class=\"note\">للاشتراك أو الاستفسار: %s</div>", html.EscapeString(st.Phone))
	}
	fmt.Fprintf(&b, "<div class=\"meta\"><span>%s</span><span>%s</span></div>", html.EscapeString(info.ClientIP), html.EscapeString(info.ClientMAC))
	b.WriteString(pageEnd())
	_, _ = w.Write([]byte(b.String()))
}

func (s *Server) renderDone(w http.ResponseWriter, st Settings, info fasInfo, code, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	redir := info.OriginURL
	if redir == "" {
		redir = "http://connectivitycheck.gstatic.com/generate_204"
	}
	var b strings.Builder
	fmt.Fprintf(&b, fasHead, html.EscapeString(st.NetName))
	fmt.Fprintf(&b, "<h1>تم الاتصال</h1><div class=\"ok\">%s</div>", html.EscapeString(msg))
	if c, ok := s.store.Card(code); ok {
		if p, ok2 := s.store.Profile(c.ProfileID); ok2 {
			fmt.Fprintf(&b, "<div class=\"note\">الباقة: <b>%s</b>", html.EscapeString(p.Name))
			if p.DataMB > 0 {
				left := remainBytes(c, p)
				fmt.Fprintf(&b, "<br>فاضل من البيانات: %s", humanBytes(left))
			}
			if p.UptimeMin > 0 {
				left := remainSec(c, p)
				fmt.Fprintf(&b, "<br>فاضل من الوقت: %s", humanDur(left))
			}
			b.WriteString("</div>")
		}
	}
	fmt.Fprintf(&b, `<div class="note">لو الإنترنت لسه مش شغال، اقفل الصفحة وافتحها تاني.</div>
<a href="%s"><button>كمّل التصفح</button></a>`, html.EscapeString(redir))
	fmt.Fprintf(&b, "<div class=\"meta\"><span>%s</span><span>%s</span></div>", html.EscapeString(info.ClientIP), html.EscapeString(info.ClientMAC))
	b.WriteString(pageEnd())
	_, _ = w.Write([]byte(b.String()))
}

func (s *Server) rateLimited(mac string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.attempts == nil {
		s.attempts = map[string][]int64{}
	}
	now := time.Now().Unix()
	keep := s.attempts[mac][:0]
	for _, t := range s.attempts[mac] {
		if now-t < 600 {
			keep = append(keep, t)
		}
	}
	keep = append(keep, now)
	s.attempts[mac] = keep
	return len(keep) > 15
}

func (s *Server) handleFASLogin(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", 400)
		return
	}
	st := s.store.Settings()
	info := parseFAS(r.PostFormValue("fas"))
	code := strings.TrimSpace(r.PostFormValue("code"))
	if info.ClientMAC == "" || code == "" {
		s.renderForm(w, st, info, "اكتب الكود الأول")
		return
	}
	if s.rateLimited(info.ClientMAC) {
		s.renderForm(w, st, info, "محاولات كتير، استنى شوية وجرب تاني")
		return
	}
	now := time.Now().Unix()
	sess, err := s.store.LoginCard(code, info.ClientMAC, info.ClientIP, now)
	if err != nil {
		s.renderForm(w, st, info, err.Error())
		return
	}
	c, _ := s.store.Card(sess.Code)
	p, _ := s.store.Profile(c.ProfileID)

	sessionMin := int(sess.LimitSec / 60)
	if sess.LimitSec > 0 && sess.LimitSec%60 != 0 {
		sessionMin++
	}
	downQuotaKB := 0
	if sess.LimitByts > 0 {
		downQuotaKB = int(sess.LimitByts / 1024)
	}
	if err := s.nds.Auth(info.ClientMAC, sessionMin, p.UpKbps, p.DownKbps, 0, downQuotaKB, base64.StdEncoding.EncodeToString([]byte(sess.Code))); err != nil {
		log.Printf("auth %s: %v", info.ClientMAC, err)
		s.store.CloseSession(sess.ID, now)
		s.renderForm(w, st, info, "مش قادر أفتح الإنترنت دلوقتي، جرب تاني")
		return
	}
	log.Printf("اتصل %s بالكارت %s (باقة %s)", info.ClientMAC, sess.Code, p.Name)
	s.renderDone(w, st, info, sess.Code, "الكارت "+sess.Code+" شغال")
}

func humanBytes(b int64) string {
	if b < 0 {
		return "بدون حد"
	}
	const mb = 1024 * 1024
	if b >= 1024*mb {
		return strconv.FormatFloat(float64(b)/(1024*mb), 'f', 2, 64) + " جيجا"
	}
	return strconv.FormatFloat(float64(b)/mb, 'f', 0, 64) + " ميجا"
}

func humanDur(sec int64) string {
	if sec < 0 {
		return "بدون حد"
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	if h > 0 {
		return fmt.Sprintf("%d ساعة و%d دقيقة", h, m)
	}
	return fmt.Sprintf("%d دقيقة", m)
}
