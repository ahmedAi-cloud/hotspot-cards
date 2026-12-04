package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// P0-A + P0-B: بنشغّل binauth.sh الحقيقي بالطريقة اللي binauth_log.sh بيستخدمها:
// بنعمله source والمتغيرات الخمسة بتتحدد، والسكربت مبيخرجش.
func runBinAuth(t *testing.T, custom string) string {
	t.Helper()
	path, err := filepath.Abs("../openwrt/binauth.sh")
	if err != nil {
		t.Fatal(err)
	}
	script := `sessiontimeout=; upload_rate=; download_rate=; upload_quota=; download_quota=
set -- "AA:BB:CC:00:00:01" "10.0.0.7" "` + custom + `"
. "` + path + `"
echo "$sessiontimeout|$upload_rate|$download_rate|$upload_quota|$download_quota"
echo "لسه شغال"`
	out, err := exec.Command("sh", "-c", script).CombinedOutput()
	if err != nil {
		t.Fatalf("السكربت خرج بخطأ (%v): %s", err, out)
	}
	return string(out)
}

func TestBinAuthSetsLimitsURLEncoded(t *testing.T) {
	// openNDS بيبعت الـ custom url-encoded
	out := runBinAuth(t, "hc1%7C09109164%7C2048%7C10240%7C1048576%7C1048576%7C60")
	if !strings.Contains(out, "60|2048|10240|1048576|1048576") {
		t.Fatalf("الحدود مش وصلت: %q", out)
	}
	if !strings.Contains(out, "لسه شغال") {
		t.Fatalf("السكربت وقف التنفيذ: %q", out)
	}
}

func TestBinAuthSetsLimitsRaw(t *testing.T) {
	out := runBinAuth(t, "hc1|48213907|5120|20480|0|0|1440")
	if !strings.Contains(out, "1440|5120|20480|0|0") {
		t.Fatalf("الحدود مش وصلت: %q", out)
	}
	if !strings.Contains(out, "لسه شغال") {
		t.Fatalf("السكربت وقف التنفيذ: %q", out)
	}
}

// كارت قديم بحروف صغيرة أو custom مفيش فيه أرقام: ميكسرش وميسيبش حدود غلط
func TestBinAuthJunkCustomKeepsRunning(t *testing.T) {
	for _, c := range []string{"", "hc1", "hc1%7Cab12cd%7Cx%7Cy%7Cz%7Cw%7Cv"} {
		out := runBinAuth(t, c)
		if !strings.Contains(out, "لسه شغال") {
			t.Fatalf("custom=%q وقف التنفيذ: %q", c, out)
		}
		if strings.Contains(out, "|") && strings.Contains(out, "x|") {
			t.Fatalf("custom=%q دخل نص مكان رقم: %q", c, out)
		}
	}
}
