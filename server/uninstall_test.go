package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// نسخة من uninstall.sh بمسارات الراوتر مبدّلة بمجلد مؤقت، عشان نجرّب الإزالة
// الحقيقية من غير ما نلمس /etc بتاع الماكينة.
func sandboxedUninstall(t *testing.T, trustedmac string) (root, script, uciLog string) {
	t.Helper()
	b, err := os.ReadFile("../uninstall.sh")
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	root = filepath.Join(tmp, "root")
	for _, d := range []string{"/init.d", "/etc/hotspotd", "/usr/bin", "/usr/lib/opennds", "/bin"} {
		if err := os.MkdirAll(root+d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []string{"opennds", "hotspotd", "firewall"} {
		if err := os.WriteFile(filepath.Join(root, "init.d", n), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	uciLog = filepath.Join(root, "uci.log")
	fake := "#!/bin/sh\necho \"$@\" >> " + uciLog + "\n" +
		"case \"$*\" in *\"get opennds.@opennds[0].trustedmac\"*) " + echoIf(trustedmac) + ";; esac\nexit 0\n"
	if err := os.WriteFile(filepath.Join(root, "bin", "uci"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}

	s := string(b)
	s = strings.ReplaceAll(s, "/etc/init.d/", root+"/init.d/")
	s = strings.ReplaceAll(s, "/etc/hotspotd/", root+"/etc/hotspotd/")
	s = strings.ReplaceAll(s, "/usr/bin/hotspotd", root+"/usr/bin/hotspotd")
	s = strings.ReplaceAll(s, "/usr/lib/opennds/", root+"/usr/lib/opennds/")
	s = strings.ReplaceAll(s, `[ "$(id -u)" = "0" ] || { echo "لازم root"; exit 1; }`, `true`)
	script = filepath.Join(tmp, "uninstall.sh")
	if err := os.WriteFile(script, []byte(s), 0o755); err != nil {
		t.Fatal(err)
	}
	return root, script, uciLog
}

func echoIf(v string) string {
	if v == "" {
		return "true"
	}
	return `echo "` + v + `"`
}

// الإزالة لازم تقول القيمة اللي شالتها من trustedmac — ممكن يكون المستخدم حاططها
// بإيده قبل التسطيب، ومن غير الرسالة دي مش هيعرف إنها اتشالت.
func TestUninstallWarnsAboutTrustedmacValue(t *testing.T) {
	root, script, uciLog := sandboxedUninstall(t, "aa:bb:cc:dd:ee:0f")
	c := exec.Command("sh", script)
	c.Env = append(os.Environ(), "PATH="+filepath.Join(root, "bin")+":"+os.Getenv("PATH"))
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	text := string(out)
	if !strings.Contains(text, "aa:bb:cc:dd:ee:0f") {
		t.Fatalf("القيمة اللي اتشالت مش مطبوعة:\n%s", text)
	}
	if !strings.Contains(text, "trustedmac") {
		t.Fatalf("مفيش تحذير عن trustedmac:\n%s", text)
	}
	if !strings.Contains(text, "uci set opennds.@opennds[0].trustedmac") {
		t.Fatalf("مفيش أمر يرجّع القيمة:\n%s", text)
	}
	b, _ := os.ReadFile(uciLog)
	if !strings.Contains(string(b), "delete opennds.@opennds[0].trustedmac") {
		t.Fatalf("trustedmac ما اتشالش:\n%s", b)
	}
}

// مفيش trustedmac: مفيش تحذير كداب، والإزالة بتكمل عادي
func TestUninstallQuietWithoutTrustedmac(t *testing.T) {
	root, script, uciLog := sandboxedUninstall(t, "")
	c := exec.Command("sh", script)
	c.Env = append(os.Environ(), "PATH="+filepath.Join(root, "bin")+":"+os.Getenv("PATH"))
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if strings.Contains(string(out), "trustedmac كان متسجل") {
		t.Fatalf("تحذير من غير قيمة:\n%s", out)
	}
	b, _ := os.ReadFile(uciLog)
	if !strings.Contains(string(b), "delete opennds.@opennds[0].trustedmac") {
		t.Fatalf("trustedmac ما اتشالش:\n%s", b)
	}
}
