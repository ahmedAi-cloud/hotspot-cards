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
	s = strings.ReplaceAll(s, `rm -f "/etc/config/$_f"`, `rm -f "`+root+`/etc/config/$_f"`)
	s = strings.ReplaceAll(s, `ADMIN_FILE="/etc/hotspotd/admin_mac"`, `ADMIN_FILE="`+root+`/admin_mac"`)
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

	// ملف opennds اتضاف بعد النسخة: لازم يتشال مع الرجوع
	extra := filepath.Join(root, "etc/config/opennds")
	if err := os.WriteFile(extra, []byte("config opennds\n"), 0o644); err != nil {
		t.Fatal(err)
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

func TestRestoreRemovesPostBackupFilesAndDisables(t *testing.T) {
	root, script := sandboxedInstall(t)
	log := filepath.Join(root, "svc.log")
	for _, n := range []string{"opennds", "hotspotd", "network", "dnsmasq"} {
		p := filepath.Join(root, "init.d", n)
		body := "#!/bin/sh\necho " + n + " \"$1\" >> " + log + "\nexit 0\n"
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	clean := filepath.Join(root, "bk/etc-config-clean.tar.gz")
	makeTar(t, clean, "backup\n")
	if err := os.WriteFile(filepath.Join(root, "bk/last.txt"), []byte(clean+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(root, "etc/config/opennds")
	if err := os.WriteFile(extra, []byte("config opennds\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("sh", script, "--restore-config").CombinedOutput(); err != nil {
		t.Fatalf("restore: %v %s", err, out)
	}
	if _, err := os.Stat(extra); err == nil {
		t.Fatal("/etc/config/opennds لسه موجود بعد الرجوع")
	}
	b, _ := os.ReadFile(log)
	for _, want := range []string{"opennds disable", "hotspotd disable"} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("مفيش %q في استدعاءات الخدمات: %s", want, b)
		}
	}
}

// --admin-mac: يقفل 8080 على جهاز واحد ويشيله من users_to_router، و off يرجّع. uci وهمي بيسجّل الأوامر.
func TestAdminMacCommand(t *testing.T) {
	root, script := sandboxedInstall(t)
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	ulog := filepath.Join(root, "uci.log")
	stub := "#!/bin/sh\necho \"$@\" >> " + ulog + "\nexit 0\n"
	if err := os.WriteFile(filepath.Join(bin, "uci"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, error) {
		c := exec.Command("sh", append([]string{script}, args...)...)
		c.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
		o, err := c.CombinedOutput()
		return string(o), err
	}
	if _, err := run("--admin-mac", "nonsense"); err == nil {
		t.Fatal("MAC غلط اتقبل")
	}
	if _, err := os.Stat(ulog); err == nil {
		t.Fatal("MAC غلط وصل لـ uci")
	}
	if o, err := run("--admin-mac", "AA:BB:CC:DD:EE:0F"); err != nil {
		t.Fatalf("set: %v %s", err, o)
	}
	b, _ := os.ReadFile(ulog)
	for _, want := range []string{
		"del_list opennds.@opennds[0].users_to_router=allow tcp port 8080",
		"add_list opennds.@opennds[0].trustedmac=aa:bb:cc:dd:ee:0f",
		"set firewall.hotspotd_admin.src_mac=aa:bb:cc:dd:ee:0f",
	} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("ناقص %q في أوامر uci:\n%s", want, b)
		}
	}
	if m, _ := os.ReadFile(filepath.Join(root, "admin_mac")); !strings.Contains(string(m), "aa:bb:cc:dd:ee:0f") {
		t.Fatalf("admin_mac ماتحفظش: %q", m)
	}
	_ = os.Remove(ulog)
	if o, err := run("--admin-mac", "off"); err != nil {
		t.Fatalf("off: %v %s", err, o)
	}
	b, _ = os.ReadFile(ulog)
	for _, want := range []string{
		"del_list opennds.@opennds[0].trustedmac=aa:bb:cc:dd:ee:0f",
		"delete firewall.hotspotd_admin.src_mac",
		"add_list opennds.@opennds[0].users_to_router=allow tcp port 8080",
	} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("off: ناقص %q:\n%s", want, b)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "admin_mac")); err == nil {
		t.Fatal("admin_mac لسه موجود بعد off")
	}
}
