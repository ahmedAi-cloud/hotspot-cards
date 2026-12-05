package main

import (
	"fmt"
	"html"
	"log"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// تصميم البوابة: غامق بلمسة حمرا (نفس شكل صفحات الشبكة القديمة).
// كل صفحة بتتبني من دالة لوحدها، ولما يتحفظ تصميم مخصص في الإعدادات بيتحط
// مكان الافتراضي بعد استبدال العلامات. لو التصميم المخصص بايظ أو ناقصه
// حقول الدخول، بنرجع للافتراضي عشان الدخول ما يقفش أبدًا.

const portalCSS = `<style>
*{box-sizing:border-box}
body{margin:0;font-family:system-ui,-apple-system,"Segoe UI",Tahoma,sans-serif;
 background:radial-gradient(120% 90% at 50% 0%,#1d2229 0%,#0d1013 60%,#08090b 100%);
 color:#e8edf2;min-height:100vh;display:flex;flex-direction:column;align-items:center;padding:0 14px 26px}
.top{width:100%;max-width:460px;background:linear-gradient(180deg,#c62828,#9e1b1b);border-radius:0 0 16px 16px;
 padding:16px 18px;text-align:center;box-shadow:0 8px 24px rgba(198,40,40,.28)}
.top h1{margin:0;font-size:19px;color:#fff;letter-spacing:.3px}
.top p{margin:6px 0 0;font-size:12.5px;color:#ffdede}
.wrap{width:100%;max-width:460px;margin-top:16px}
.panel{background:#151a1f;border:1px solid #262d35;border-radius:16px;padding:18px 16px;
 box-shadow:0 14px 34px rgba(0,0,0,.45)}
h2{font-size:15px;margin:0 0 12px;color:#fff;font-weight:700}
label{display:block;font-size:12.5px;color:#9fb0c0;margin:0 0 8px}
.codeinput{width:100%;padding:16px 12px;font-size:24px;letter-spacing:6px;text-align:center;
 background:#0b0e11;color:#fff;border:2px solid #2c343d;border-radius:12px;
 font-family:ui-monospace,Menlo,Consolas,monospace}
.codeinput:focus{outline:none;border-color:#e53935;box-shadow:0 0 0 3px rgba(229,57,53,.18)}
button{width:100%;margin-top:14px;padding:14px;font-size:15.5px;font-weight:700;color:#fff;
 background:linear-gradient(180deg,#e53935,#c62828);border:0;border-radius:12px}
button:active{background:#9e1b1b}
button.ghost{background:#1d242b;color:#cfdae5;border:1px solid #2c343d;font-weight:600}
.err{background:#3a1414;color:#ffb4ab;border:1px solid #6d2020;border-radius:10px;padding:10px 12px;font-size:13px;margin-bottom:12px}
.ok{background:#12301f;color:#8ff0b5;border:1px solid #1e5c39;border-radius:10px;padding:10px 12px;font-size:13px;margin-bottom:12px}
.note{font-size:12.5px;color:#93a4b4;margin-top:12px;line-height:1.8}
.grid{display:grid;grid-template-columns:1fr 1fr;gap:10px;margin-top:4px}
.box{background:#0e1216;border:1px solid #232a32;border-radius:12px;padding:12px}
.box span{display:block;font-size:11.5px;color:#8c9dac;margin-bottom:6px}
.box b{font-size:16px;color:#fff;font-weight:700}
.bar{height:12px;background:#0b0e11;border:1px solid #232a32;border-radius:999px;overflow:hidden;margin-top:14px}
.bar i{display:block;height:100%;background:linear-gradient(90deg,#e53935,#ff7043);width:0}
.barline{display:flex;justify-content:space-between;font-size:11.5px;color:#8c9dac;margin-top:8px}
table{width:100%;border-collapse:collapse;font-size:13px}
th,td{padding:10px 4px;text-align:right;border-bottom:1px solid #232a32;white-space:nowrap;font-size:12.5px}
th{color:#8c9dac;font-weight:600;font-size:11.5px}
td{color:#e8edf2}
tr:last-child td{border-bottom:0}
.meta{display:flex;justify-content:space-between;font-size:11px;color:#66757f;margin-top:14px;direction:ltr}
</style>`

func portalHead(title string) string {
	return `<!doctype html><html lang="ar" dir="rtl"><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=device-width, initial-scale=1">` +
		`<title>` + html.EscapeString(title) + `</title>` + portalCSS + `</head><body>`
}

func portalTop(net, sub string) string {
	return fmt.Sprintf(`<div class="top"><h1>%s</h1><p>%s</p></div><div class="wrap">`,
		html.EscapeString(net), html.EscapeString(sub))
}

func portalFoot() string { return `</div></body></html>` }

// fillTemplate: استبدال علامات {{name}} بالقيم. العلامات الغلط بتتشال زي ما هي
// عشان التصميم المخصص ما يبوظش.
func fillTemplate(tpl string, vars map[string]string) string {
	for k, v := range vars {
		tpl = strings.ReplaceAll(tpl, "{{"+k+"}}", v)
	}
	return tpl
}

func mbps(kbps int) string {
	if kbps <= 0 {
		return "بدون حد"
	}
	v := math.Round(float64(kbps)/1024.0*10) / 10
	return strconv.FormatFloat(v, 'f', -1, 64) + " ميجا"
}

// speedCell: السرعة بالميجا للتحميل والرفع في خانة واحدة.
func speedCell(down, up int) string {
	if down <= 0 && up <= 0 {
		return "بدون حد"
	}
	return mbps(down) + " / " + mbps(up)
}

func daysLeft(c *Card, p *Profile, now int64) (int, bool) {
	if p.ValidityDays <= 0 || c.FirstUsed <= 0 {
		return 0, false
	}
	end := c.FirstUsed + int64(p.ValidityDays)*86400
	rem := end - now
	if rem < 0 {
		rem = 0
	}
	return int((rem + 86399) / 86400), true
}

// usageHTML: صناديق الاستهلاك + شريط النسبة، بتستخدم في صفحة الحالة.
func usageHTML(c *Card, p *Profile, sess *Session, now int64) string {
	var b strings.Builder
	usedBytes := c.UsedBytes
	if sess != nil && sess.LastBytes > usedBytes {
		usedBytes = sess.LastBytes
	}
	dataLimit := int64(p.DataMB) * 1024 * 1024
	dataLeft, hasData := int64(-1), p.DataMB > 0
	if hasData {
		dataLeft = dataLimit - usedBytes
		if dataLeft < 0 {
			dataLeft = 0
		}
	}
	timeLeft := int64(-1)
	if sess != nil && sess.LimitSec > 0 {
		timeLeft = sess.LimitSec - sess.LastSec
		if timeLeft < 0 {
			timeLeft = 0
		}
	}
	pct := 0.0
	if hasData && dataLimit > 0 {
		pct = float64(usedBytes) / float64(dataLimit) * 100
	}
	if p.ValidityDays > 0 && c.FirstUsed > 0 {
		elapsed := float64(now-c.FirstUsed) / float64(int64(p.ValidityDays)*86400) * 100
		if elapsed > pct {
			pct = elapsed
		}
	}
	if pct > 100 {
		pct = 100
	}
	fmt.Fprintf(&b, `<div class="grid">`)
	fmt.Fprintf(&b, `<div class="box"><span>المتبقي من الباقة</span><b>%s</b></div>`, humanBytes(dataLeft))
	fmt.Fprintf(&b, `<div class="box"><span>المستهلك</span><b>%s</b></div>`, humanBytes(usedBytes))
	if timeLeft >= 0 {
		fmt.Fprintf(&b, `<div class="box"><span>المتبقي من الوقت</span><b>%s</b></div>`, humanDur(timeLeft))
	} else {
		fmt.Fprintf(&b, `<div class="box"><span>المتبقي من الوقت</span><b>بدون حد</b></div>`)
	}
	if d, ok := daysLeft(c, p, now); ok {
		fmt.Fprintf(&b, `<div class="box"><span>الأيام المتبقية</span><b>%d يوم</b></div>`, d)
	} else {
		fmt.Fprintf(&b, `<div class="box"><span>الأيام المتبقية</span><b>بدون حد</b></div>`)
	}
	b.WriteString(`</div>`)
	fmt.Fprintf(&b, `<div class="bar"><i style="width:%.0f%%"></i></div>`, pct)
	fmt.Fprintf(&b, `<div class="barline"><span>%s مستهلك</span><span>%.0f%%</span></div>`,
		humanBytes(usedBytes), pct)
	return b.String()
}

// ---------- صفحة الدخول ----------

// qrCodeFromURL: كود الكارت اللي جاي من الـQR المطبوع على الكارت.
// الـQR بيفتح http://<الراوتر>/c/<الكود> وانت لسه مش متصل، فـopenNDS بيحوّلك
// لصفحة الدخول ومعاه الرابط الأصلي في originurl — والكود بيوصل منه.
// بنقبل كمان ?c=<الكود> احتياطيًا.
func qrCodeFromURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	var code string
	if strings.HasPrefix(u.Path, "/c/") {
		code = u.Path[len("/c/"):]
	}
	if code == "" {
		code = u.Query().Get("c")
	}
	code = strings.ToUpper(strings.Trim(strings.TrimSpace(code), "/"))
	if code == "" || len(code) > 24 {
		return ""
	}
	for _, r := range code {
		if !(r >= '0' && r <= '9') && !(r >= 'A' && r <= 'Z') {
			return ""
		}
	}
	return code
}

// prefillInput: بيملا خانة الكود بالكود اللي في الـQR. للتصميم المخصص بنعملها
// بسكربت صغير، عشان تشتغل مع أي تصميم فيه input[name=code].
// ملاحظة: جرّبنا نمسح الـquery من شريط العنوان بـhistory.replaceState وارتجعنا عنه:
// بعد المسح، refresh قبل الدخول بيرجّع صفحة «افتح الصفحة من الشبكة» (الـblob مابقاش
// في العنوان)، وده أسوأ من إن الكود يفضل في الـhistory — والكود مطبوع على الكارت
// أصلًا وموثّق في INSTALL-AR.
func prefillInput(page, code string) string {
	if code == "" {
		return page
	}
	js := `<script>(function(){var v="` + code + `";var a=document.querySelectorAll('input[name="code"],#code');for(var i=0;i<a.length;i++){if(!a[i].value){a[i].value=v;}}})();</script>`
	if i := strings.LastIndex(page, "</body>"); i >= 0 {
		return page[:i] + js + page[i:]
	}
	return page + js
}

func (s *Server) portalLogin(st Settings, info fasInfo, tid, errMsg string) string {
	vars := map[string]string{
		"net":   html.EscapeString(st.NetName),
		"error": "",
		"ip":    html.EscapeString(info.ClientIP),
		"mac":   html.EscapeString(info.ClientMAC),
		"tid":   html.EscapeString(tid),
		"raw":   html.EscapeString(info.Raw),
		"note":  html.EscapeString(st.Note),
		"phone": html.EscapeString(st.Phone),
	}
	if errMsg != "" {
		vars["error"] = `<div class="err">` + html.EscapeString(errMsg) + `</div>`
	}
	prefill := qrCodeFromURL(info.OriginURL)
	if tpl := strings.TrimSpace(st.PortalLogin); tpl != "" && loginTemplateOK(tpl) {
		return prefillInput(fillTemplate(tpl, vars), prefill)
	}
	codeVal := ""
	if prefill != "" {
		codeVal = ` value="` + html.EscapeString(prefill) + `"`
	}
	var b strings.Builder
	b.WriteString(portalHead(st.NetName))
	b.WriteString(portalTop(st.NetName, "اتصل بالإنترنت بكارت الشحن"))
	b.WriteString(`<div class="panel">`)
	b.WriteString(vars["error"])
	b.WriteString(`<form method="post" action="/login" autocomplete="off">`)
	fmt.Fprintf(&b, `<input type="hidden" name="fas" value="%s"><input type="hidden" name="t" value="%s">`,
		vars["raw"], vars["tid"])
	b.WriteString(`<label>كود الكارت</label>
<input type="text" name="code" class="codeinput" dir="ltr" inputmode="numeric" autocapitalize="characters" autocomplete="off" spellcheck="false" autofocus placeholder="0000 0000" maxlength="20"` + codeVal + `>
<button type="submit">اتصل</button>
<button type="button" class="ghost" onclick="location.href='/prices'">الأسعار</button>
</form>`)
	if st.Note != "" {
		fmt.Fprintf(&b, `<div class="note">%s</div>`, vars["note"])
	}
	if st.Phone != "" {
		fmt.Fprintf(&b, `<div class="note">للاشتراك أو الاستفسار: %s</div>`, vars["phone"])
	}
	b.WriteString(`</div>`)
	fmt.Fprintf(&b, `<div class="meta"><span>%s</span><span>%s</span></div>`, vars["ip"], vars["mac"])
	b.WriteString(portalFoot())
	return b.String()
}

// loginTemplateOK: أي تصميم مخصص لازم يحتوي على حقل الكود وفورم الدخول، وإلا الدخول بيقف.
func loginTemplateOK(tpl string) bool {
	return strings.Contains(tpl, `name="code"`) && strings.Contains(tpl, "/login")
}

// ---------- صفحة الحالة ----------

func (s *Server) portalStatus(st Settings, info fasInfo, sess *Session, c *Card, p *Profile, msg, extra string) string {
	now := time.Now().Unix()
	usage := usageHTML(c, p, sess, now)
	vars := map[string]string{
		"net":     html.EscapeString(st.NetName),
		"code":    html.EscapeString(c.Code),
		"profile": html.EscapeString(p.Name),
		"usage":   usage,
		"msg":     html.EscapeString(msg),
		"phone":   html.EscapeString(st.Phone),
		"ip":      html.EscapeString(info.ClientIP),
		"mac":     html.EscapeString(info.ClientMAC),
		"extra":   extra,
	}
	if msg != "" {
		vars["msg"] = `<div class="ok">` + html.EscapeString(msg) + `</div>`
	}
	if tpl := strings.TrimSpace(st.PortalStatus); tpl != "" {
		return fillTemplate(tpl, vars)
	}
	var b strings.Builder
	b.WriteString(portalHead(st.NetName))
	b.WriteString(portalTop(st.NetName, "حالة الاشتراك"))
	b.WriteString(`<div class="panel">`)
	b.WriteString(vars["msg"])
	if msg != "" {
		b.WriteString(`<h2>تم الاتصال</h2>`)
	}
	fmt.Fprintf(&b, `<h2>كارت %s</h2><label>%s · %s تحميل / %s رفع</label>`,
		vars["code"], vars["profile"], mbps(p.DownKbps), mbps(p.UpKbps))
	b.WriteString(usage)
	b.WriteString(extra)
	b.WriteString(`<button class="ghost" type="button" onclick="location.href='/prices'">الأسعار</button>`)
	if st.Phone != "" {
		fmt.Fprintf(&b, `<div class="note">للاشتراك أو الاستفسار: %s</div>`, vars["phone"])
	}
	b.WriteString(`</div>`)
	fmt.Fprintf(&b, `<div class="meta"><span>%s</span><span>%s</span></div>`, vars["ip"], vars["mac"])
	b.WriteString(portalFoot())
	return b.String()
}

// ---------- صفحة الأسعار ----------

func (s *Server) portalPrices(st Settings) string {
	var rows strings.Builder
	for _, p := range s.store.Profiles() {
		data := "بدون حد"
		if p.DataMB > 0 {
			data = humanBytes(int64(p.DataMB) * 1024 * 1024)
		}
		days := "بدون حد"
		if p.ValidityDays > 0 {
			days = strconv.Itoa(p.ValidityDays) + " يوم"
		}
		price := "—"
		if p.Price > 0 {
			price = strconv.FormatFloat(p.Price, 'f', 0, 64) + " جنيه"
		}
		fmt.Fprintf(&rows, `<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>`,
			html.EscapeString(p.Name), speedCell(p.DownKbps, p.UpKbps),
			html.EscapeString(data), html.EscapeString(days), html.EscapeString(price))
	}
	vars := map[string]string{
		"net":   html.EscapeString(st.NetName),
		"rows":  rows.String(),
		"phone": html.EscapeString(st.Phone),
		"back":  "/fas",
	}
	if tpl := strings.TrimSpace(st.PortalPrices); tpl != "" {
		return fillTemplate(tpl, vars)
	}
	var b strings.Builder
	b.WriteString(portalHead(st.NetName))
	b.WriteString(portalTop(st.NetName, "أسعار الاشتراك"))
	b.WriteString(`<div class="panel"><h2>الباقات</h2><table>
<tr><th>الباقة</th><th>السرعة</th><th>البيانات</th><th>المدة</th><th>السعر</th></tr>`)
	b.WriteString(rows.String())
	b.WriteString(`</table>`)
	b.WriteString(`<button class="ghost" type="button" onclick="location.href='/fas'">رجوع للدخول</button>`)
	if st.Phone != "" {
		fmt.Fprintf(&b, `<div class="note">للاشتراك أو الاستفسار: %s</div>`, vars["phone"])
	}
	b.WriteString(`</div>`)
	b.WriteString(portalFoot())
	return b.String()
}

// statusPage: صفحة الحالة لأي جهاز. لو الكارت مش موجود بنرجع لصفحة الدخول.
func (s *Server) statusPage(w http.ResponseWriter, st Settings, info fasInfo, sess *Session, code, msg, extra string) {
	c, ok := s.store.Card(code)
	if !ok {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(s.portalLogin(st, info, s.issueTicket(info), "مش قادر ألاقي الكارت، اكتب الكود تاني")))
		return
	}
	p, _ := s.store.Profile(c.ProfileID)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(s.portalStatus(st, info, sess, c, &p, msg, extra)))
}

// handleFASStatus: /status — استهلاك الجهاز نفسه بس.
// ممنوع أي ?code= من جهاز تاني: ده كان بيخلي الصفحة أداة تخمين أكواد (code oracle)
// لأن الكود الصح بيرجّع صفحة كارت والغلط بيرجّع فورم.
func (s *Server) handleFASStatus(w http.ResponseWriter, r *http.Request) {
	st := s.store.Settings()
	info := parseFAS(r.URL.Query().Get("fas"))
	if info.ClientMAC != "" {
		if err := s.checkNeighbor(info); err != nil {
			log.Printf("صفحة حالة مرفوضة (%s / %s): %v", info.ClientIP, info.ClientMAC, err)
			s.renderBlocked(w, st)
			return
		}
		if sess, ok := s.store.ActiveSessionByMAC(info.ClientMAC); ok {
			s.statusPage(w, st, info, sess, sess.Code, "", "")
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(s.portalLogin(st, info, s.issueTicket(info), "")))
}

func (s *Server) handleFASPrices(w http.ResponseWriter, r *http.Request) {
	st := s.store.Settings()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(s.portalPrices(st)))
}
