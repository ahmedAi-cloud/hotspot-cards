package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// بنشغّل binauth.sh الحقيقي بالطريقة اللي binauth_log.sh بيستخدمها:
// بيتحمّل بـ source بعد ما الخمسة متغيرات تبقى صفر، وبيترجع الخمسة أرقام على stdout.
// نداء auth_client بيمرر: method, mac, redir, useragent, ip, token, custom.
func runBinAuth(t *testing.T, custom string) string {
	t.Helper()
	path, err := filepath.Abs("../openwrt/binauth.sh")
	if err != nil {
		t.Fatal(err)
	}
	script := `sessiontimeout=0
upload_rate=0
download_rate=0
upload_quota=0
download_quota=0
set -- "auth_client" "AA:BB:CC:00:00:01" "http%3A%2F%2Fexample.com%2F" "Mozilla" "10.0.0.7" "tok123" "` + custom + `"
. "` + path + `"
echo "$sessiontimeout $upload_rate $download_rate $upload_quota $download_quota"
echo "لسه شغال"`
	out, err := exec.Command("sh", "-c", script).CombinedOutput()
	if err != nil {
		t.Fatalf("السكربت خرج بخطأ (%v): %s", err, out)
	}
	return string(out)
}

func wantLine(t *testing.T, out, want string) {
	t.Helper()
	if !strings.Contains(out, want) {
		t.Fatalf("متوقع %q في: %q", want, out)
	}
	if !strings.Contains(out, "لسه شغال") {
		t.Fatalf("السكربت وقف التنفيذ: %q", out)
	}
}

// المسار الحقيقي: صفحتنا بتبعته base64url وopenNDS بيعمل عليه url-encode
func TestBinAuthBase64URLFromRealFAS(t *testing.T) {
	custom := encodeCustom(customField(Session{RateUp: 2048, RateDown: 10240,
		QuotaUpKB: 1048576, QuotaDnKB: 1048576, LimitSec: 3600}, "09109164"))
	wantLine(t, runBinAuth(t, custom), "60 2048 10240 1048576 1048576")
}

// نفس الحاجة بعد ما openNDS يعمل url-encode
func TestBinAuthURLEncodedBase64(t *testing.T) {
	custom := "aGMxfDA5MTA5MTY0fDIwNDh8MTAyNDB8MTA0ODU3NnwxMDQ4NTc2fDYw"
	wantLine(t, runBinAuth(t, custom), "60 2048 10240 1048576 1048576")
}

// custom خام (المسار الاحتياطي ndsctl) وكمان بصيغة %7C القديمة
func TestBinAuthRawAndPercent(t *testing.T) {
	wantLine(t, runBinAuth(t, "hc1|48213907|5120|20480|0|0|1440"), "1440 5120 20480 0 0")
	wantLine(t, runBinAuth(t, "hc1%7C09109164%7C2048%7C10240%7C1048576%7C1048576%7C60"), "60 2048 10240 1048576 1048576")
}

// كارت قديم بحروف أو custom بايظ: ميكسرش وميسيبش حدود غلط
func TestBinAuthJunkCustomKeepsRunning(t *testing.T) {
	for _, c := range []string{"", "bmE=", "hc1", "hc1%7Cab12cd%7Cx%7Cy%7Cz%7Cw%7Cv"} {
		out := runBinAuth(t, c)
		if !strings.Contains(out, "لسه شغال") {
			t.Fatalf("custom=%q وقف التنفيذ: %q", c, out)
		}
		if strings.Contains(out, "x y") {
			t.Fatalf("custom=%q دخل نص مكان رقم: %q", c, out)
		}
	}
}

// الاختبار اللي بيثبت إن الفئة كلها متغطية: نفس اللي بيتبعت من السيرفر
// بيمشي من غير أي تدخل بشري لحد الخمسة أرقام اللي openNDS بيقراها.
func TestCustomRoundTripThroughBinAuth(t *testing.T) {
	sess := Session{RateUp: 4096, RateDown: 20480, QuotaUpKB: 0, QuotaDnKB: 2097152, LimitSec: 90}
	code := "12345678"
	custom := encodeCustom(customField(sess, code))
	out := runBinAuth(t, custom)
	wantLine(t, out, "2 4096 20480 0 2097152") // 90 ثانية بتتقرب لفوق = دقيقتين
	_ = time.Now()
}
