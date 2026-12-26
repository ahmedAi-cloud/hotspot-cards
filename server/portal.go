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
html{background:#090a10}
body{margin:0;min-height:100vh;padding:22px 14px 28px;color:#f7f7fb;font-family:Tahoma,Arial,sans-serif;
 background:#090a10;background:radial-gradient(ellipse at 50% -8%,rgba(255,38,61,.30),transparent 48%),
 radial-gradient(ellipse at 100% 100%,rgba(145,0,35,.22),transparent 40%),
 linear-gradient(160deg,#090a10,#11131d 55%,#07080d);display:flex;flex-direction:column;align-items:center}
.wrap{width:100%;max-width:440px}
.hero{text-align:center;margin-bottom:18px}
.signal{position:relative;width:100px;height:100px;margin:0 auto 4px}
.ring{position:absolute;inset:0;border-radius:50%;border:1px solid rgba(255,64,87,.28)}
.ring.r2{inset:12px;border-color:rgba(255,64,87,.42)}
.pulse{position:absolute;top:24px;left:24px;width:52px;height:52px;border-radius:50%;
 border:2px solid rgba(255,64,87,.7);animation:pulse 2.4s ease-out infinite}
.wifi-mark{position:absolute;top:24px;left:24px;width:52px;height:52px;border-radius:50%;
 background:linear-gradient(145deg,#ff344b,#9e001f);box-shadow:0 0 30px rgba(255,38,61,.5),inset 0 1px 0 rgba(255,255,255,.3)}
.wifi-mark svg{display:block;width:28px;height:28px;margin:12px auto;fill:none;stroke:#fff;stroke-width:2.8;stroke-linecap:round}
@keyframes pulse{0%{transform:scale(1);opacity:.9}100%{transform:scale(1.8);opacity:0}}
@media(prefers-reduced-motion:reduce){.pulse{animation:none;display:none}}
.brand{font-size:22px;font-weight:900;letter-spacing:1.5px;direction:ltr;color:#fff}
h1{margin:8px 0 2px;font-size:17px;color:#e6e7ee;line-height:1.5}
h1 b{color:#ff4057}
.panel{position:relative;padding:20px 16px 16px;border:1px solid rgba(255,255,255,.1);border-radius:20px;
 background:#14151f;background:linear-gradient(160deg,rgba(255,255,255,.075),rgba(255,255,255,.02));
 box-shadow:0 20px 50px rgba(0,0,0,.45)}
.panel:before{content:"";position:absolute;top:-1px;left:22%;right:22%;height:2px;
 background:linear-gradient(90deg,transparent,#ff263d,transparent)}
h2{font-size:14.5px;margin:0 0 10px;color:#fff;font-weight:700;text-align:center}
label{display:block;margin:0 0 10px;text-align:center;color:#e6e7ee;font-size:14px;font-weight:bold}
.pw{position:relative;direction:ltr}
.codeinput{display:block;width:100%;height:58px;padding:0 44px;border-radius:14px;
 border:1px solid rgba(255,255,255,.16);outline:none;color:#fff;background:rgba(5,6,12,.7);
 font-family:Consolas,Menlo,monospace;font-size:21px;font-weight:bold;letter-spacing:3px;
 text-align:center;direction:ltr;-webkit-appearance:none;appearance:none}
.codeinput::placeholder{color:#767b8b;font-family:Tahoma,Arial,sans-serif;font-size:14px;font-weight:normal;letter-spacing:0}
.codeinput:focus{border-color:#ff263d;box-shadow:0 0 0 4px rgba(255,38,61,.16)}
.eye{position:absolute;right:4px;top:11px;width:36px;height:36px;padding:7px;border:0;background:none;color:#8b90a0;cursor:pointer}
.eye.on{color:#ff5266}
.eye svg{display:block;width:22px;height:22px;fill:none;stroke:currentColor;stroke-width:2;stroke-linecap:round;stroke-linejoin:round}
.btn,.back{display:block;width:100%;min-height:52px;margin-top:12px;padding:0 12px;border:0;border-radius:14px;
 color:#fff;font:inherit;font-size:16.5px;font-weight:bold;line-height:52px;text-align:center;
 text-decoration:none;cursor:pointer;-webkit-appearance:none;appearance:none}
.btn{background:linear-gradient(100deg,#ff334b,#bd0028 75%,#8e001e);box-shadow:0 10px 24px rgba(255,20,55,.3)}
.btn:active{transform:scale(.98)}
.btn.busy{opacity:.7;cursor:wait}
.back{min-height:46px;line-height:44px;font-size:14.5px;border:1px solid rgba(255,90,110,.5);background:rgba(255,38,61,.1)}
.note{text-align:center;color:#b9aeb3;font-size:12px;line-height:1.8;margin:12px 4px 0}
.note:empty{display:none}
.err,.ok{margin:0 0 14px;padding:10px 12px;border-radius:12px;text-align:center;font-size:13.5px}
.err{color:#ffb3bc;background:rgba(255,38,61,.12);border:1px solid rgba(255,90,110,.4)}
.ok{color:#9af0b8;background:rgba(40,200,110,.1);border:1px solid rgba(60,210,120,.4)}
.grid{display:grid;grid-template-columns:1fr 1fr;gap:10px;margin-top:4px}
.box{background:rgba(5,6,12,.55);border:1px solid rgba(255,255,255,.08);border-radius:14px;padding:12px}
.box span{display:block;font-size:11px;color:#9a9fb0;margin-bottom:6px}
.box b{font-size:16px;color:#fff;font-weight:700}
.bar{height:11px;background:rgba(5,6,12,.7);border:1px solid rgba(255,255,255,.1);border-radius:999px;overflow:hidden;margin-top:14px}
.bar i{display:block;height:100%;background:linear-gradient(90deg,#ff334b,#ff7a45);width:0}
.barline{display:flex;justify-content:space-between;font-size:11px;color:#9a9fb0;margin-top:8px}
table{width:100%;border-collapse:collapse;font-size:13px}
th,td{padding:10px 4px;text-align:center;border-bottom:1px solid rgba(255,255,255,.08);white-space:nowrap;font-size:12.5px}
th{color:#9a9fb0;font-weight:600;font-size:11px}
td{color:#f0f0f5}
tr:last-child td{border-bottom:0}
.wa{display:flex;align-items:center;justify-content:center;gap:8px;width:100%;min-height:52px;margin-top:14px;
 border-radius:14px;background:linear-gradient(100deg,#2bd766,#179c46);color:#fff;font-weight:bold;
 font-size:15px;text-decoration:none}
.badge{display:inline-block;padding:5px 14px;border-radius:999px;font-size:12.5px;font-weight:bold;
 color:#fff;background:linear-gradient(100deg,#ff334b,#bd0028)}
.price-cell{color:#ffd166;font-weight:bold}
.meta{display:flex;flex-wrap:wrap;justify-content:space-between;direction:ltr;margin-top:14px;color:#5f6575;font-size:10.5px;font-family:Consolas,Menlo,monospace}
</style>`

// loginScript: زرار إظهار/إخفاء الكود، ومنع إرسال الكود مرتين لو المستخدم
// دبّس «اتصل» أكتر من مرة. من غير JS النموذج لسه شغال عادي (progressive enhancement).
const loginScript = `<script>(function(){
var i=document.getElementById('code'),e=document.getElementById('eyeBtn'),
f=document.getElementById('loginForm'),b=document.getElementById('goBtn'),
label=b?b.innerHTML:'',sent=false;
if(e){e.onclick=function(){
var hide=i.style.webkitTextSecurity!=='disc';
i.style.webkitTextSecurity=i.style.textSecurity=hide?'disc':'none';
e.className=hide?'eye on':'eye';
};}
if(f){f.onsubmit=function(){
if(sent)return false;
sent=true;if(b){b.className='btn busy';b.innerHTML='جاري الاتصال...';}
};}
window.onpageshow=function(){sent=false;if(b){b.className='btn';b.innerHTML=label;}};
})();</script>`

const wifiMarkSVG = `<svg viewBox="0 0 32 32"><path d="M3 11.5a20 20 0 0 1 26 0M7.5 16.5a13 13 0 0 1 17 0M12 21.5a6 6 0 0 1 8 0"/><path d="M16 26.5h.01"/></svg>`

func portalHead(title string) string {
	return `<!doctype html><html lang="ar" dir="rtl"><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=device-width, initial-scale=1">` +
		`<meta name="theme-color" content="#090a10">` +
		`<title>` + html.EscapeString(title) + `</title>` + portalCSS + `</head><body>`
}

// portalTop: الهوية البصرية فوق كل صفحة (أيقونة واي فاي نابضة + اسم الشبكة + عنوان الصفحة)،
// وبيفتح <div class="wrap"> اللي بيتقفل في portalFoot.
func portalTop(net, sub string) string {
	return fmt.Sprintf(`<div class="hero"><div class="signal" aria-hidden="true">`+
		`<span class="ring"></span><span class="ring r2"></span><span class="pulse"></span>`+
		`<div class="wifi-mark">%s</div></div><div class="brand">%s</div><h1>%s</h1></div><div class="wrap">`,
		wifiMarkSVG, html.EscapeString(net), html.EscapeString(sub))
}

func portalFoot() string { return `</div></body></html>` }

// waDigits: رقم الواتساب بصيغة wa.me (أرقام بس، وكود مصر 20 قبل الرقم المحلي
// لو بادئ بصفر). لو الإعداد فاضي أو مفيهوش أرقام بيرجع فاضي (مفيش زرار).
func waDigits(phone string) string {
	var b strings.Builder
	for _, r := range phone {
		if r >= '0' && r <= '9' {
			b.WriteByte(byte(r))
		}
	}
	d := b.String()
	if d == "" {
		return ""
	}
	if strings.HasPrefix(d, "0") {
		d = "20" + d[1:]
	} else if !strings.HasPrefix(d, "20") {
		d = "20" + d
	}
	return d
}

// waButton: زرار واتساب بالرقم المحفوظ في إعدادات الشبكة. بيستخدم في صفحة
// الأسعار عشان اللي عايز باقة غير الموجودة يكلم صاحب الشبكة على طول.
func waButton(phone, label string) string {
	digits := waDigits(phone)
	if digits == "" {
		return ""
	}
	return fmt.Sprintf(`<a class="wa" href="https://wa.me/%s" target="_blank" rel="noopener">`+
		`<svg viewBox="0 0 32 32" width="20" height="20" fill="#fff"><path d="M16 3C9 3 3 9 3 16c0 2.5.7 4.8 1.9 6.8L3 29l6.4-1.8A13 13 0 0 0 16 29c7 0 13-6 13-13S23 3 16 3z"/></svg>%s</a>`,
		digits, html.EscapeString(label))
}

// fillTemplate: استبدال علامات {{name}} بالقيم. العلامات الغلط بتتشال زي ما هي
// عشان التصميم المخصص ما يبوظش.
func fillTemplate(tpl string, vars map[string]string) string {
	for k, v := range vars {
		tpl = strings.ReplaceAll(tpl, "{{"+k+"}}", v)
	}
	return tpl
}

// fillRows: بيدوّر على {{#rows}}...{{/rows}} في التصميم المخصص، ولو لقاها بيكرر
// اللي جواها لكل باقة (بمتغيرات name/speed/data/days/price) بدل صف الجدول الثابت
// اللي السيرفر بيولده — عشان المستخدم يقدر يغيّر أعمدة الجدول بملف بس، من غير
// ما يحتاج تحديث للبرنامج نفسه (زي تخصيص بوابة MikroTik).
func fillRows(tpl string, rowVars []map[string]string) (string, bool) {
	const start, end = "{{#rows}}", "{{/rows}}"
	si := strings.Index(tpl, start)
	if si < 0 {
		return tpl, false
	}
	ei := strings.Index(tpl[si+len(start):], end)
	if ei < 0 {
		return tpl, false
	}
	ei += si + len(start)
	rowTpl := tpl[si+len(start) : ei]
	var out strings.Builder
	for _, rv := range rowVars {
		out.WriteString(fillTemplate(rowTpl, rv))
	}
	return tpl[:si] + out.String() + tpl[ei+len(end):], true
}

func mbps(kbps int) string {
	if kbps <= 0 {
		return "بدون حد"
	}
	v := math.Round(float64(kbps)/1024.0*10) / 10
	return strconv.FormatFloat(v, 'f', -1, 64) + " ميجا"
}

// roundedGB: حجم الباقة في صفحة الأسعار لأقرب رقم صحيح بالجيجا (2000 ميجا بتبقى
// "2 جيجا" مش "1.95 جيجا") — عشان الرقم يبقى الرقم اللي البايع قصده، مش الناتج
// الدقيق لتحويل الميجا. صفحة الاستهلاك (usageHTML) لسه بتستخدم humanBytes
// العادية لأن المتبقي/المستهلك محتاج يبقى بالظبط مش مقرّب.
func roundedGB(mb int) string {
	if mb <= 0 {
		return "بدون حد"
	}
	if mb >= 1024 {
		return strconv.Itoa(int(math.Round(float64(mb)/1024.0))) + " جيجا"
	}
	return strconv.Itoa(mb) + " ميجا"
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
	} else if sess == nil {
		// مفيش جلسة شغالة (كارت خلص أو جلسة اتقفلت): بنحسب من الكارت نفسه
		// عشان الصفحة تفضل تقول المتبقي الحقيقي مش «بدون حد».
		timeLeft = remainSec(c, *p)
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

// autoSubmitQR: الكود جاي من الـQR، فبنضغط زرار «اتصل» بدل العميل: نفس الفورم
// ونفس /login. بيتنادى من أول فتح للصفحة بس (handleFASGet) — مش من صفحة فيها
// خطأ ولا من ?login=1. sessionStorage بيمنع التكرار لو العميل عمل رجوع أو
// تحديث. بنستنى pageshow لأن سكربت الصفحة بيرجّع الزرار لحالته الأصلية عنده.
func autoSubmitQR(page, code string) string {
	if code == "" {
		return page
	}
	js := `<script>(function(){var v="` + code + `",done=false;window.addEventListener('pageshow',function(ev){` +
		`if(done||ev.persisted)return;done=true;setTimeout(function(){` +
		`var i=document.querySelector('input[name="code"]'),f=i&&i.form;if(!f||i.value!==v)return;` +
		`try{var k='qrsent:'+v;if(sessionStorage.getItem(k))return;sessionStorage.setItem(k,'1');}catch(e){}` +
		`var b=f.querySelector('button[type="submit"],input[type="submit"]');if(b){b.click();}else{f.submit();}` +
		`},0);});})();</script>`
	if i := strings.LastIndex(page, "</body>"); i >= 0 {
		return page[:i] + js + page[i:]
	}
	return page + js
}

// portalURL: عنوان صفحة الحالة اللي العميل يحفظه (لو عارفين الهوست).
func portalURL(host string) string {
	host = strings.TrimSpace(host)
	if host == "" {
		return ""
	}
	return html.EscapeString("http://" + host + "/status")
}

func (s *Server) portalLogin(st Settings, info fasInfo, tid, errMsg string) string {
	vars := map[string]string{
		"net":    html.EscapeString(st.NetName),
		"error":  "",
		"ip":     html.EscapeString(info.ClientIP),
		"mac":    html.EscapeString(info.ClientMAC),
		"tid":    html.EscapeString(tid),
		"raw":    html.EscapeString(formRaw(info)),
		"note":   html.EscapeString(st.Note),
		"phone":  html.EscapeString(st.Phone),
		"portal": portalURL(info.PortalHost),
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
	b.WriteString(`<form id="loginForm" method="post" action="/login" autocomplete="off">`)
	fmt.Fprintf(&b, `<input type="hidden" name="fas" value="%s"><input type="hidden" name="t" value="%s">`,
		vars["raw"], vars["tid"])
	b.WriteString(`<label for="code">كود الكارت</label>
<div class="pw">
<input id="code" type="text" name="code" class="codeinput" dir="ltr" inputmode="numeric" autocapitalize="characters" autocomplete="off" spellcheck="false" autofocus placeholder="0000 0000" maxlength="20"` + codeVal + `>
<button type="button" class="eye" id="eyeBtn" aria-label="إظهار أو إخفاء الكود"><svg viewBox="0 0 24 24"><path d="M1 12s4-7 11-7 11 7 11 7-4 7-11 7S1 12 1 12z"/><circle cx="12" cy="12" r="3"/></svg></button>
</div>
<button class="btn" id="goBtn" type="submit">اتصل</button>
<button type="button" class="back" onclick="location.href='` + pricesHref(info.Raw) + `'">الأسعار</button>
</form>`)
	if st.Note != "" {
		fmt.Fprintf(&b, `<div class="note">%s</div>`, vars["note"])
	}
	b.WriteString(`<button type="button" class="back" onclick="location.href='/status'">شوف استهلاكي</button>`)
	if vars["portal"] != "" {
		fmt.Fprintf(&b, `<div class="note">العنوان ده بيوريك استهلاكك في أي وقت: <b dir="ltr">%s</b></div>`, vars["portal"])
	}
	if st.Phone != "" {
		fmt.Fprintf(&b, `<div class="note">للاشتراك أو الاستفسار: %s</div>`, vars["phone"])
	}
	b.WriteString(loginScript)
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

// ألوان صندوق الرسالة فوق صفحة الحالة
const (
	toneOK   = "ok"   // تمام (متصل / اتصلت)
	toneBad  = "err"  // مشكلة (الكارت خلص، متوقف)
	toneNote = "note" // معلومة عادية
)

// btnStyle: شكل الزرار الأساسي (.btn) زي portalCSS.
const btnStyle = `<style>.btn{display:block;width:100%;min-height:52px;margin-top:14px;padding:0 12px;border:0;border-radius:14px;` +
	`color:#fff;font:bold 16.5px/52px Tahoma,Arial,sans-serif;text-align:center;cursor:pointer;-webkit-appearance:none;appearance:none;` +
	`background:linear-gradient(100deg,#ff334b,#bd0028 75%,#8e001e);box-shadow:0 10px 24px rgba(255,20,55,.3)}` +
	`.btn:active{transform:scale(.98)}</style>`

// withBtnStyle: زراير {{extra}} («كمل»، «إدخال كارت جديد») بنحطها إحنا في
// التصميم المخصص، والتصميم ممكن مايكونش فيه لون .btn فتطلع بشكل المتصفح.
// الستايل بيتحط أول الـhead، فأي .btn في التصميم نفسه بيغلبه.
func withBtnStyle(page string) string {
	if !strings.Contains(page, `class="btn"`) {
		return page
	}
	return strings.Replace(page, "<head>", "<head>"+btnStyle, 1)
}

func (s *Server) portalStatus(st Settings, info fasInfo, sess *Session, c *Card, p *Profile, msg, tone, extra string) string {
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
		cls := tone
		if cls == "" {
			cls = toneNote
		}
		vars["msg"] = `<div class="` + cls + `">` + html.EscapeString(msg) + `</div>`
	}
	if tpl := strings.TrimSpace(st.PortalStatus); tpl != "" {
		return withBtnStyle(fillTemplate(tpl, vars))
	}
	var b strings.Builder
	b.WriteString(portalHead(st.NetName))
	b.WriteString(portalTop(st.NetName, "حالة الاشتراك"))
	b.WriteString(`<div class="panel">`)
	b.WriteString(vars["msg"])
	if msg != "" && tone == toneOK {
		b.WriteString(`<h2>تم الاتصال</h2>`)
	}
	fmt.Fprintf(&b, `<h2>كارت %s</h2><label>%s · %s تحميل / %s رفع</label>`,
		vars["code"], vars["profile"], mbps(p.DownKbps), mbps(p.UpKbps))
	b.WriteString(usage)
	b.WriteString(extra)
	// الأرقام بتتغيّر وانت بتتصفّح، فالصفحة بتحدّث نفسها (إلا لو فيها تحويل openNDS)
	if !strings.Contains(extra, `http-equiv="refresh"`) {
		b.WriteString(`<div class="note">الصفحة بتتحدّث لوحدها كل 30 ثانية.</div>`)
		b.WriteString(`<script>setTimeout(function(){location.reload()},30000)</script>`)
	}
	b.WriteString(`<button class="back" type="button" onclick="location.reload()">تحديث</button>`)
	b.WriteString(`<button class="back" type="button" onclick="location.href='` + pricesHref(info.Raw) + `'">الأسعار</button>`)
	// مفيش زرار كارت جديد ثابت هنا: العميل المتصل والكارت فيه رصيد مالوش لازمة
	// بيه. صفحة الكارت الخلصان (lastCardPage) بتبعت «إدخال كارت جديد» في extra.
	if st.Phone != "" {
		fmt.Fprintf(&b, `<div class="note">للاشتراك أو الاستفسار: %s</div>`, vars["phone"])
	}
	b.WriteString(`</div>`)
	fmt.Fprintf(&b, `<div class="meta"><span>%s</span><span>%s</span></div>`, vars["ip"], vars["mac"])
	b.WriteString(portalFoot())
	return b.String()
}

// ---------- صفحة الأسعار ----------

func (s *Server) portalPrices(st Settings, info fasInfo) string {
	var rows strings.Builder
	rowVars := make([]map[string]string, 0)
	for _, p := range s.store.Profiles() {
		data := "بدون حد"
		if p.DataMB > 0 {
			data = roundedGB(p.DataMB)
		}
		days := "بدون حد"
		if p.ValidityDays > 0 {
			days = strconv.Itoa(p.ValidityDays) + " يوم"
		}
		price := "—"
		if p.Price > 0 {
			price = strconv.FormatFloat(p.Price, 'f', 0, 64) + " جنيه"
		}
		rv := map[string]string{
			"name":  html.EscapeString(p.Name),
			"speed": html.EscapeString(mbps(p.DownKbps) + " / " + mbps(p.UpKbps)),
			"data":  html.EscapeString(data),
			"days":  html.EscapeString(days),
			"price": html.EscapeString(price),
		}
		rowVars = append(rowVars, rv)
		fmt.Fprintf(&rows, `<tr><td><span class="badge">%s</span></td><td>%s</td><td><span class="price-cell">%s</span></td></tr>`,
			rv["days"], rv["data"], rv["price"])
	}
	vars := map[string]string{
		"net":   html.EscapeString(st.NetName),
		"rows":  rows.String(),
		"phone": html.EscapeString(st.Phone),
		"back":  loginHref(info.Raw),
		"login": loginHref(info.Raw),
		"wa":    waButton(st.Phone, "عايز باقة حسب طلبك؟ كلّمنا"),
	}
	if tpl := strings.TrimSpace(st.PortalPrices); tpl != "" {
		if out, ok := fillRows(tpl, rowVars); ok {
			tpl = out
		}
		return fillTemplate(tpl, vars)
	}
	var b strings.Builder
	b.WriteString(portalHead(st.NetName))
	b.WriteString(portalTop(st.NetName, "أسعار الاشتراك"))
	b.WriteString(`<div class="panel"><h2>الباقات</h2><table>
<tr><th>المدة</th><th>الحجم</th><th>السعر</th></tr>`)
	b.WriteString(rows.String())
	b.WriteString(`</table>`)
	b.WriteString(`<button class="back" type="button" onclick="location.href='` + loginHref(info.Raw) + `'">رجوع للدخول</button>`)
	b.WriteString(vars["wa"])
	if st.Phone != "" {
		fmt.Fprintf(&b, `<div class="note">للاشتراك أو الاستفسار: %s</div>`, vars["phone"])
	}
	b.WriteString(`</div>`)
	b.WriteString(portalFoot())
	return b.String()
}

// pricesStarterTemplate: نسخة قابلة للتعديل من صفحة الأسعار الافتراضية — بمتغيرات
// {{net}}/{{phone}}/{{wa}} وصف واحد متكرر بين {{#rows}}..{{/rows}} لكل باقة
// (name/speed/data/days/price). دي اللي بتترجع لما المستخدم يدوس «انسخ الافتراضي»
// في محرر تصميم البوابة، عشان يقدر يغيّر أعمدة الجدول بنفسه من الملف وبس —
// من غير ما يحتاج تحديث للبرنامج، زي تخصيص بوابة MikroTik بملف.
func pricesStarterTemplate() string {
	var b strings.Builder
	b.WriteString(portalHead("{{net}}"))
	b.WriteString(portalTop("{{net}}", "أسعار الاشتراك"))
	b.WriteString(`<div class="panel"><h2>الباقات</h2><table>
<tr><th>المدة</th><th>الحجم</th><th>السعر</th></tr>
{{#rows}}<tr><td><span class="badge">{{days}}</span></td><td>{{data}}</td><td><span class="price-cell">{{price}}</span></td></tr>{{/rows}}
</table>`)
	b.WriteString(`<button class="back" type="button" onclick="location.href='{{login}}'">رجوع للدخول</button>`)
	b.WriteString(`{{wa}}`)
	b.WriteString(`<div class="note">للاشتراك أو الاستفسار: {{phone}}</div>`)
	b.WriteString(`</div>`)
	b.WriteString(portalFoot())
	return b.String()
}

// statusPage: صفحة الحالة لأي جهاز. لو الكارت مش موجود بنرجع لصفحة الدخول.
func (s *Server) statusPage(w http.ResponseWriter, st Settings, info fasInfo, sess *Session, code, msg, tone, extra string) {
	c, ok := s.store.Card(code)
	if !ok {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(s.portalLogin(st, info, s.issueTicket(info), "مش قادر ألاقي الكارت، اكتب الكود تاني")))
		return
	}
	p, _ := s.store.Profile(c.ProfileID)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(s.portalStatus(st, info, sess, c, &p, msg, tone, extra)))
}

// handleFASStatus: /status — استهلاك الجهاز نفسه بس.
// ممنوع أي ?code= من جهاز تاني: ده كان بيخلي الصفحة أداة تخمين أكواد (code oracle)
// لأن الكود الصح بيرجّع صفحة كارت والغلط بيرجّع فورم.
func (s *Server) handleFASStatus(w http.ResponseWriter, r *http.Request) {
	st := s.store.Settings()
	info := parseFAS(r.URL.Query().Get("fas"))
	info.PortalHost = r.Host
	// زيارة يدوية للعنوان (مفيش blob جاي من تحويل openNDS): بنجيب الـMAC من
	// جدول جيران الراوتر بناءً على IP الطلب الحقيقي نفسه (مش من أي حاجة العميل
	// بعتها)، عشان "اتابع استهلاكي" يشتغل من غير ما تحتاج تدخل من صفحة الدخول
	// تاني كل مرة — العنوان /status بس كفاية.
	if info.ClientMAC == "" && s.neigh != nil {
		if ip := remoteHost(r.RemoteAddr); ip != "" {
			if mac, err := s.neigh(ip); err == nil && mac != "" {
				info.ClientIP = ip
				info.ClientMAC = mac
			}
		}
	}
	if info.ClientMAC != "" {
		if err := s.checkNeighbor(info); err != nil {
			log.Printf("صفحة حالة مرفوضة (%s / %s): %v", info.ClientIP, info.ClientMAC, err)
			s.renderBlocked(w, st)
			return
		}
		goURL := safeGoParam(r.URL.Query().Get("go"))
		if sess, ok := s.store.ActiveSessionByMAC(info.ClientMAC); ok {
			s.statusPage(w, st, info, sess, sess.Code, "انت متصل ✓", toneOK, s.continueBtn(goURL))
			return
		}
		// الكارت خلص أو الجلسة اتقفلت: صفحة المتبقي (صفر) وزر إدخال كارت —
		// مش فورم فاضي. نفس المعاملة في /fas.
		if last, ok := s.store.LastSessionByMAC(info.ClientMAC); ok && last.Ended > 0 &&
			time.Now().Unix()-last.Ended < lastCardWindowSec {
			s.lastCardPage(w, st, info, last)
			return
		}
	}
	// وصل هنا بعد توثيق openNDS بس لسه مش لاقي الجهاز في جدول الجيران
	// (بيحصل لحظة الاتصال): مانوقفوش على فورم دخول بعد ما نجح. بنحدّث
	// الصفحة مرة واحدة، ولو لسه مفيش، بنوريه فورم الدخول.
	if r.URL.Query().Get("ok") != "" && r.URL.Query().Get("r") == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(fasPage(st.NetName,
			`<meta http-equiv="refresh" content="2;url=/status?ok=1&r=1">`+
				`<h1>{{net}}</h1><div class="ok">انت متصل ✓</div>`+
				`<p class="sub">بنجيب استهلاكك…</p>`+
				`<button type="button" onclick="location.href='/status'">شوف استهلاكي</button>`)))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(s.portalLogin(st, info, s.issueTicket(info), "")))
}

func (s *Server) handleFASPrices(w http.ResponseWriter, r *http.Request) {
	st := s.store.Settings()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(s.portalPrices(st, parseFAS(r.URL.Query().Get("fas")))))
}
