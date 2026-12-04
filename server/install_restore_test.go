package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// نسخة من install.sh بمسارات الراوتر مبدّلة بـ مجلد مؤقت، عشان نجرّب الرجوع
// الحقيقي من غير ما نلمس /etc/config بتاع الماكينة.
func sandboxedInstall(t *testing.T) (root, script string) {
	t.Helper()
	b, err := os.ReadFile("../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	root = filepath.Join(tmp, "root")
	for _, d := range []string{"/etc/config", "/init.d", "/bk"} {
		if err := os.MkdirAll(root+d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []string{"opennds", "hotspotd", "network", "dnsmasq"} {
		p := filepath.Join(root, "init.d", n)
		if err := os.WriteFile(p, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "etc/config/network"), []byte("current\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := string(b)
	s = strings.ReplaceAll(s, "/etc/init.d/", root+"/init.d/")
	s = strings.ReplaceAll(s, " /etc/config", " "+root+"/etc/config")
	s = strings.ReplaceAll(s, `BK_DIR="/root/hotspot-backups"`, `BK_DIR="`+root+`/bk"`)
	s = strings.ReplaceAll(s, `[ "$(id -u)" = "0" ] || die`, `true || die`)
	script = filepath.Join(tmp, "install.sh")
	if err := os.WriteFile(script, []byte(s), 0o755); err != nil {
		t.Fatal(err)
	}
	return root, script
}

func makeTar(t *testing.T, out, content string) {
	t.Helper()
	src := filepath.Join(t.TempDir(), "src")
	if err := os.MkdirAll(filepath.Join(src, "etc/config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "etc/config/network"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("tar", "czf", out, "-C", src, "etc/config")
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("tar: %v %s", err, o)
	}
}

// نسخة تالفة ماتلمسش /etc/config خالص، والنسخة السليمة بترجّع الملفات.
func TestInstallShRestoreConfigSafe(t *testing.T) {
	root, script := sandboxedInstall(t)
	cfg := filepath.Join(root, "etc/config/network")
	clean := filepath.Join(root, "bk/etc-config-clean.tar.gz")
	makeTar(t, clean, "backup\n")
	broken := filepath.Join(root, "bk/broken.tar.gz")
	if err := os.WriteFile(broken, []byte("مش tar خالص"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1) tar تالف: لازم يفشل ويسيب الإعدادات زي ما هي
	if err := os.WriteFile(filepath.Join(root, "bk/last.txt"), []byte(broken+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("sh", script, "--restore-config").CombinedOutput()
	if err == nil {
		t.Fatalf("الرجوع من tar تالف نجح المفروض يفشل: %s", out)
	}
	if b, _ := os.ReadFile(cfg); string(b) != "current\n" {
		t.Fatalf("tar تالف غيّر /etc/config: %q", b)
	}

	// 2) النسخة النضيفة: بترجّع الملف
	if err := os.WriteFile(filepath.Join(root, "bk/last.txt"), []byte(clean+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = exec.Command("sh", script, "--restore-config").CombinedOutput()
	if err != nil {
		t.Fatalf("الرجوع من نسخة سليمة فشل: %v %s", err, out)
	}
	if b, _ := os.ReadFile(cfg); string(b) != "backup\n" {
		t.Fatalf("/etc/config مااترجّعش: %q", b)
	}
}
