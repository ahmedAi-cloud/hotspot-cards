package main

import (
	"os"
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
set -- "auth_client" "AA:BB:CC:00:00:01" "http%3A%2F%2Fexample.com%2F" "Mozilla" "10.0.0.7" "tok123" "$HC_TEST"
. "` + path + `"
echo "$sessiontimeout $upload_rate $download_rate $upload_quota $download_quota"
echo "لسه شغال"`
	cmd := exec.Command("sh", "-c", script)
	// الـ custom بيمرر من البيئة عشان أي رمز فيه يفضل زي ما هو مش يتفسر بالشل
	cmd.Env = append(os.Environ(), "HC_TEST="+custom)
	out, err := cmd.CombinedOutput()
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

// المسار الحقيقي: صفحتنا بتبعت custom خام (مش base64) وopenNDS بيعمل عليه url-encode
func TestBinAuthRealFASPath(t *testing.T) {
	custom := encodeCustom(customField(Session{RateUp: 2048, RateDown: 10240,
		QuotaUpKB: 1048576, QuotaDnKB: 1048576, LimitSec: 3600}, "09109164"))
	wantLine(t, runBinAuth(t, custom), "3600 2048 10240 1048576 1048576")
}

// مسار احتياطي قديم (base64url) لسه موجود في binauth.sh لو حد استخدمه، لكنه
// بيعتمد على أمر "base64 -d" الخارجي — ده مش مضمون على كل صورة OpenWrt (ده
// أصل المشكلة اللي حصلت فعليًا: عميل حقيقي اتوثّق من غير أي rate limit لإن
// الراوتر مفيهوش base64. المسار الحقيقي بقى TestBinAuthRealFASPath فوق،
// اللي ميعتمدش على الأمر ده أصلاً).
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
	wantLine(t, out, "90 4096 20480 0 2097152")
	_ = time.Now()
}

// كارت قديم مستورد بشرطة (8YAN-PSY9) لازم ياخد حدوده زي الجديد بالظبط
func TestBinAuthLegacyDashedCodeGetsLimits(t *testing.T) {
	sess := Session{RateUp: 1024, RateDown: 4096, QuotaUpKB: 0, QuotaDnKB: 524288, LimitSec: 86400}
	custom := encodeCustom(customField(sess, "8YAN-PSY9"))
	out := runBinAuth(t, custom)
	wantLine(t, out, "86400 1024 4096 0 524288")
	// وكمان الخام زي ما المسار الاحتياطي بيبعته
	wantLine(t, runBinAuth(t, "hc1|8YAN-PSY9|1024|4096|0|524288|86400"), "86400 1024 4096 0 524288")
}

// الطريقة القديمة اللي بتسقط: أي حاجة مش حروف وأرقام كانت بتترفض
func TestBinAuthRejectsReallyJunkCode(t *testing.T) {
	out := runBinAuth(t, "hc1|AB$CD|1024|4096|0|524288|86400")
	if strings.Contains(out, "86400 1024") {
		t.Fatalf("كود فيه رموز اتقبل: %q", out)
	}
}
