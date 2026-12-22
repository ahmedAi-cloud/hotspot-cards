package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// ndsctl الحقيقي بيتطابق مع الـMAC بحروف صغيرة بس جوه جدول عملائه، وبيرجع
// "not found" لو بعتناله بحروف كبيرة حتى لو العميل متصل فعلاً (الباج ده قفّل
// قطع أجهزة متصلة فعلاً على راوتر حقيقي). الداتابيز عندنا بتخزن الـMAC بحروف
// كبيرة دايمًا، فلازم NDS.Auth/Deauth يحولوا لحروف صغيرة قبل أي نداء لـndsctl.
func TestNDSLowercasesMAC(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "calls.log")
	stub := filepath.Join(dir, "ndsctl")
	script := "#!/bin/sh\necho \"$@\" >> " + logPath + "\nexit 0\n"
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatalf("stub: %v", err)
	}
	n := &NDS{Path: stub}

	if err := n.Auth("AA:BB:CC:DD:EE:FF", 0, 1024, 2048, 0, 0, "x"); err != nil {
		t.Fatalf("auth: %v", err)
	}
	if err := n.Deauth("AA:BB:CC:DD:EE:FF"); err != nil {
		t.Fatalf("deauth: %v", err)
	}
	b, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("log: %v", err)
	}
	calls := string(b)
	if strings.Contains(calls, "AA:BB:CC:DD:EE:FF") {
		t.Fatalf("المفروض الـMAC يتبعت بحروف صغيرة لـndsctl: %s", calls)
	}
	if !strings.Contains(calls, "aa:bb:cc:dd:ee:ff") {
		t.Fatalf("المفروض الـMAC بحروف صغيرة يبقى موجود: %s", calls)
	}
}

// ndsctl بيرجع exit 4 «thread is busy» لو طلب تاني شغال في نفس اللحظة.
// المفروض نعيد لحد ما ينجح، مش نعتبره فشل (قطع الجهاز اللي خرج كان بيضيع كده).
func TestNDSRetriesWhenBusy(t *testing.T) {
	oldWait := ndsBusyWait
	ndsBusyWait = time.Millisecond
	defer func() { ndsBusyWait = oldWait }()

	dir := t.TempDir()
	count := filepath.Join(dir, "n")
	stub := filepath.Join(dir, "ndsctl")
	// أول مرتين busy، التالتة تنجح
	script := "#!/bin/sh\nn=$(cat " + count + " 2>/dev/null || echo 0)\nn=$((n+1))\necho $n > " + count + "\n" +
		"if [ $n -le 2 ]; then echo 'ndsctl thread is busy, please try later.'; exit 4; fi\necho ok\n"
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatalf("stub: %v", err)
	}
	n := &NDS{Path: stub}
	if err := n.Deauth("AA:BB:CC:DD:EE:FF"); err != nil {
		t.Fatalf("المفروض يعيد لحد ما ينجح: %v", err)
	}
	b, _ := os.ReadFile(count)
	if strings.TrimSpace(string(b)) != "3" {
		t.Fatalf("المفروض 3 محاولات، حصل %q", strings.TrimSpace(string(b)))
	}
}

// الفشل الحقيقي (مش busy) مايتعادش.
func TestNDSNoRetryOnRealError(t *testing.T) {
	dir := t.TempDir()
	count := filepath.Join(dir, "n")
	stub := filepath.Join(dir, "ndsctl")
	script := "#!/bin/sh\nn=$(cat " + count + " 2>/dev/null || echo 0)\necho $((n+1)) > " + count + "\necho 'Client not found'; exit 1\n"
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatalf("stub: %v", err)
	}
	n := &NDS{Path: stub}
	if err := n.Deauth("AA:BB:CC:DD:EE:FF"); err == nil {
		t.Fatal("المفروض يرجع خطأ")
	}
	b, _ := os.ReadFile(count)
	if strings.TrimSpace(string(b)) != "1" {
		t.Fatalf("المفروض محاولة واحدة، حصل %q", strings.TrimSpace(string(b)))
	}
}
