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
	s = strings.ReplaceAll(s, `HCONF="/etc/hotspotd/hotspotd.conf"`, `HCONF="`+root+`/hotspotd.conf"`)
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

// --admin-mac: القفل جوّه hotspotd (سطر ADMIN_MAC في الإعدادات)، من غير ما يلمس openNDS
// ولا الفايروول (trustedmac كان بيدّي إنترنت ببلاش وبيقفل اللوحة على الكل).
func TestAdminMacCommand(t *testing.T) {
	root, script := sandboxedInstall(t)
	conf := filepath.Join(root, "hotspotd.conf")
	if err := os.WriteFile(conf, []byte("API_ADDR=\"192.168.1.1:8080\"\nFASKEY=\"k\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	ulog := filepath.Join(root, "uci.log")
	if err := os.WriteFile(filepath.Join(bin, "uci"), []byte("#!/bin/sh\necho \"$@\" >> "+ulog+"\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	slog := filepath.Join(root, "svc.log")
	if err := os.WriteFile(filepath.Join(root, "init.d", "hotspotd"), []byte("#!/bin/sh\necho hotspotd \"$1\" >> "+slog+"\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, error) {
		c := exec.Command("sh", append([]string{script}, args...)...)
		c.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
		o, err := c.CombinedOutput()
		return string(o), err
	}
	readConf := func() string { b, _ := os.ReadFile(conf); return string(b) }

	before := readConf()
	for _, bad := range []string{"nonsense", "AA:BB:CC", "ZZ:BB:CC:DD:EE:FF"} {
		if _, err := run("--admin-mac", bad); err == nil {
			t.Fatalf("MAC غلط اتقبل: %s", bad)
		}
	}
	if readConf() != before {
		t.Fatal("MAC غلط غيّر ملف الإعدادات")
	}

	if o, err := run("--admin-mac", "aa:bb:cc:dd:ee:0f"); err != nil {
		t.Fatalf("set: %v %s", err, o)
	}
	c := readConf()
	if !strings.Contains(c, `ADMIN_MAC="AA:BB:CC:DD:EE:0F"`) || !strings.Contains(c, `FASKEY="k"`) {
		t.Fatalf("الإعدادات بعد set: %q", c)
	}
	if b, _ := os.ReadFile(slog); !strings.Contains(string(b), "hotspotd restart") {
		t.Fatalf("hotspotd ما اتعملوش restart: %s", b)
	}
	// مفيش أي لمس لـ uci (openNDS/الفايروول) في الوضع الجديد
	if b, err := os.ReadFile(ulog); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if strings.Contains(l, "set ") || strings.Contains(l, "add_list") || strings.Contains(l, "del_list") || strings.Contains(l, "commit") || strings.Contains(l, "delete") {
				t.Fatalf("--admin-mac غيّر uci: %s", l)
			}
		}
	}

	// تكرار نفسه ما بيكرّرش السطر
	if _, err := run("--admin-mac", "AA:BB:CC:DD:EE:0F"); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(readConf(), "ADMIN_MAC="); n != 1 {
		t.Fatalf("سطر ADMIN_MAC اتكرر %d مرة", n)
	}

	// off: يشيل السطر ويسيب الباقي
	if o, err := run("--admin-mac", "off"); err != nil {
		t.Fatalf("off: %v %s", err, o)
	}
	c = readConf()
	if strings.Contains(c, "ADMIN_MAC") || !strings.Contains(c, `FASKEY="k"`) {
		t.Fatalf("الإعدادات بعد off: %q", c)
	}
}

// ترقية من v1.0.17: لو فيه admin_mac قديم، بنشيل trustedmac وقاعدة الفايروول ونرجّع 8080.
func TestAdminMacLegacyCleanup(t *testing.T) {
	root, script := sandboxedInstall(t)
	if err := os.WriteFile(filepath.Join(root, "hotspotd.conf"), []byte("FASKEY=\"k\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "admin_mac"), []byte("aa:bb:cc:dd:ee:0f\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	_ = os.MkdirAll(bin, 0o755)
	ulog := filepath.Join(root, "uci.log")
	if err := os.WriteFile(filepath.Join(bin, "uci"), []byte("#!/bin/sh\necho \"$@\" >> "+ulog+"\ncase \"$*\" in *\"get opennds.@opennds[0].trustedmac\"*) echo aa:bb:cc:dd:ee:0f;; esac\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	c := exec.Command("sh", script, "--admin-mac", "AA:BB:CC:DD:EE:0F")
	c.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
	if o, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, o)
	}
	b, _ := os.ReadFile(ulog)
	for _, want := range []string{
		"delete opennds.@opennds[0].trustedmac",
		"delete firewall.hotspotd_admin.src_mac",
		"add_list opennds.@opennds[0].users_to_router=allow tcp port 8080",
	} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("ناقص %q:\n%s", want, b)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "admin_mac")); err == nil {
		t.Fatal("الملف القديم لسه موجود")
	}
}

// الملف القديم اتمسح لكن trustedmac لسه في uci: لازم يتشال برضه.
func TestTrustedmacCleanupWithoutFile(t *testing.T) {
	root, script := sandboxedInstall(t)
	if err := os.WriteFile(filepath.Join(root, "hotspotd.conf"), []byte("FASKEY=\"k\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	_ = os.MkdirAll(bin, 0o755)
	ulog := filepath.Join(root, "uci.log")
	fake := "#!/bin/sh\necho \"$@\" >> " + ulog + "\ncase \"$*\" in *\"get opennds.@opennds[0].trustedmac\"*) echo aa:bb:cc:dd:ee:0f;; esac\nexit 0\n"
	if err := os.WriteFile(filepath.Join(bin, "uci"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	c := exec.Command("sh", script, "--admin-mac", "off")
	c.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
	if o, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, o)
	}
	b, _ := os.ReadFile(ulog)
	if !strings.Contains(string(b), "delete opennds.@opennds[0].trustedmac") {
		t.Fatalf("trustedmac ما اتشالش:\n%s", b)
	}
}

func TestUninstallRemovesTrustedmac(t *testing.T) {
	b, err := os.ReadFile("../uninstall.sh")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "delete opennds.@opennds[0].trustedmac") {
		t.Fatal("uninstall.sh مابيشيلش trustedmac")
	}
}
