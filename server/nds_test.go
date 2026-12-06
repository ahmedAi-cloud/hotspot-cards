package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
