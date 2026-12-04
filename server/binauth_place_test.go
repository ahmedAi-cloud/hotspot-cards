package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// بيطلّع دالة binauth_place من install.sh نفسه، عشان الاختبار يشغّل الكود
// الحقيقي اللي على الراوتر مش نسخة منه.
func binauthPlaceFn(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	sh := string(b)
	start := strings.Index(sh, "# --- binauth-place:")
	end := strings.Index(sh, "# --- binauth-place end ---")
	if start < 0 || end < 0 || end < start {
		t.Fatal("مش لاقي بلوك binauth-place في install.sh")
	}
	p := filepath.Join(t.TempDir(), "fn.sh")
	if err := os.WriteFile(p, []byte(sh[start:end]), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// fakeBin بيعمل مجلد فيه apk/opkg مزيفين. النص الفاضي = الأداة مش موجودة.
func fakeBin(t *testing.T, apkOut, opkgOut string) string {
	t.Helper()
	dir := t.TempDir()
	if apkOut != "" {
		os.WriteFile(filepath.Join(dir, "apk"), []byte("#!/bin/sh\necho \""+apkOut+"\"\n"), 0o755)
	}
	if opkgOut != "" {
		os.WriteFile(filepath.Join(dir, "opkg"), []byte("#!/bin/sh\necho \""+opkgOut+"\"\n"), 0o755)
	}
	return dir
}

func runPlace(t *testing.T, fn, master, root, bin string) string {
	t.Helper()
	cmd := exec.Command("sh", "-c", `. "$1"; binauth_place "$2" "$3"`, "sh", fn, master, root)
	cmd.Env = append(os.Environ(), "PATH="+bin+":/usr/bin:/bin:/usr/sbin:/sbin")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("binauth_place فشل: %v\n%s", err, out)
	}
	return strings.TrimSpace(string(out))
}

func masterFile(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "binauth.sh")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n# master\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func writeLog(t *testing.T, root, body string) {
	t.Helper()
	d := filepath.Join(root, "usr/lib/opennds")
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "binauth_log.sh"), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

// openNDS 10.3.1 (اللي بييجي مع 25.12): مفيش خيار uci، والمسار مكتوب جوه السكربت
func TestBinauthPlacedWhereOpenNDS10LoadsIt(t *testing.T) {
	root := t.TempDir()
	writeLog(t, root, "exitlevel=0\ncustombinauthpath=\"/usr/lib/opennds/custombinauth.sh\"\nif [ -e \"$custombinauthpath\" ]; then\n\t. $custombinauthpath\nfi\n")
	master := masterFile(t)
	out := runPlace(t, binauthPlaceFn(t), master, root, fakeBin(t, "opennds-10.3.1-r0 description: openNDS", ""))

	wantFixed := filepath.Join(root, "usr/lib/opennds/custombinauth.sh")
	if !strings.HasPrefix(out, "10.3.1 fixed ok ") || !strings.HasSuffix(out, wantFixed) {
		t.Fatalf("القرار غلط: %q (متوقع 10.3.1 fixed %s)", out, wantFixed)
	}
	got, err := os.ReadFile(wantFixed)
	if err != nil {
		t.Fatalf("السكربت مش موجود على المسار اللي 10.3.1 بيقراه: %v", err)
	}
	if string(got) != "#!/bin/sh\n# master\n" {
		t.Fatalf("النسخة اللي على المسار مش نسخة الأصل: %q", got)
	}
}

// 11.x: بيقرا uci custombinauth (ومعاه المسار الثابت كاحتياط)
func TestBinauthPlacedForOpenNDS11UsesUci(t *testing.T) {
	root := t.TempDir()
	writeLog(t, root, "custombinauthpath=$(ndscfg get_option_from_config custombinauth 2> /dev/null)\nif [ -e \"$custombinauthpath\" ]; then\n\t. \"$custombinauthpath\"\nfi\n")
	master := masterFile(t)
	out := runPlace(t, binauthPlaceFn(t), master, root, fakeBin(t, "opennds-11.2.0-r1 description: openNDS", ""))
	if !strings.HasPrefix(out, "11.2.0 uci ok ") {
		t.Fatalf("القرار غلط على 11.x: %q", out)
	}
}

// من غير apk/opkg: بنعرف النسخة من السكربت نفسه
func TestBinauthPlaceFallsBackToScriptContent(t *testing.T) {
	root := t.TempDir()
	writeLog(t, root, "custombinauthpath=\"/usr/lib/opennds/custombinauth.sh\"\n")
	master := masterFile(t)
	out := runPlace(t, binauthPlaceFn(t), master, root, fakeBin(t, "", ""))
	if !strings.HasPrefix(out, "unknown fixed ok ") {
		t.Fatalf("القرار غلط من غير أدوات الحزم: %q", out)
	}
}

// 10.x بيعمل source للسكربت، فالمتغيرات لازم تكون موجودة بالاسم اللي بيعرفه
func TestBinAuthSetsVariablesForOpenNDS10(t *testing.T) {
	script, err := filepath.Abs("../openwrt/binauth.sh")
	if err != nil {
		t.Fatal(err)
	}
	sess := Session{RateUp: 4096, RateDown: 20480, QuotaUpKB: 0, QuotaDnKB: 2097152, LimitSec: 90}
	custom := encodeCustom(customField(sess, "12345678"))

	runner := filepath.Join(t.TempDir(), "r.sh")
	body := "SCRIPT=\"$2\"\nCUSTOM=\"$1\"\nset -- auth_client AA:BB:CC:00:00:01 http://x ua 10.0.0.5 tok \"$CUSTOM\"\n. \"$SCRIPT\"\necho \"$session_length|$sessiontimeout|$upload_rate|$download_rate|$upload_quota|$download_quota\"\n"
	if err := os.WriteFile(runner, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("sh", runner, custom, script).CombinedOutput()
	if err != nil {
		t.Fatalf("تشغيل السكربت فشل: %v\n%s", err, out)
	}
	got := strings.TrimSpace(string(out))
	if got != "90|90|4096|20480|0|2097152" {
		t.Fatalf("المتغيرات غلط: %q", got)
	}
}

// اللوج لازم يقول ثانية مش دقيقة
func TestBinAuthLogSaysSeconds(t *testing.T) {
	b, err := os.ReadFile("../openwrt/binauth.sh")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "جلسة $HC_SESS دقيقة") {
		t.Fatal("اللوج لسه بيقول دقيقة والقيمة ثواني")
	}
}

// لو النسخة على المسار الثابت فشلت، لازم يقول fail مش ok
func TestBinauthPlaceReportsCopyFailure(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "usr/lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	// نخلي usr/lib/opennds ملف عادي بدل مجلد، فالمسار الثابت مش هيتكتب
	if err := os.WriteFile(filepath.Join(root, "usr/lib/opennds"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	master := masterFile(t)
	out := runPlace(t, binauthPlaceFn(t), master, root, fakeBin(t, "opennds-10.3.1-r0", ""))
	if !strings.HasPrefix(out, "10.3.1 fixed fail ") {
		t.Fatalf("الفشل مش مبلّغ عنه: %q", out)
	}
}

// الإزالة لازم تشيل النسخة اللي openNDS 10.x بيقراها
func TestUninstallRemovesCustomBinAuth(t *testing.T) {
	b, err := os.ReadFile("../uninstall.sh")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "rm -f /usr/lib/opennds/custombinauth.sh") {
		t.Fatal("uninstall.sh مش بيشيل /usr/lib/opennds/custombinauth.sh")
	}
}

// resolve_script: SHA256SUMS موجود بس مفيهوش سطر الملف = مفيش تسطيب
func TestResolveScriptFailsWithoutChecksumLine(t *testing.T) {
	sh, err := os.ReadFile("../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	src := string(sh)
	start := strings.Index(src, "# --- fetch-block:")
	end := strings.Index(src, "# --- fetch-block end ---")
	if start < 0 || end < start {
		t.Fatal("مش لاقي بلوك fetch في install.sh")
	}
	fn := filepath.Join(t.TempDir(), "fn.sh")
	os.WriteFile(fn, []byte(src[start:end]), 0o644)

	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "binauth.sh"), []byte("#!/bin/sh\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte("deadbeef  hotspotd-linux-amd64\n"), 0o644)

	runner := filepath.Join(t.TempDir(), "r.sh")
	body := "BASE=\"file://" + dir + "\"\n" +
		"say() { :; }\nwarn() { :; }\n" +
		". \"$1\"\n" +
		"fetch() { cp \"${1#file://}\" \"$2\"; }\n" +
		"resolve_script binauth.sh /nonexistent/binauth.sh >/dev/null && echo OK || echo FAIL\n"
	os.WriteFile(runner, []byte(body), 0o644)

	out, err := exec.Command("sh", runner, fn).CombinedOutput()
	if err != nil {
		t.Fatalf("تشغيل فشل: %v\n%s", err, out)
	}
	if strings.TrimSpace(string(out)) != "FAIL" {
		t.Fatalf("اتسطّب من غير بصمة: %q", out)
	}
}
