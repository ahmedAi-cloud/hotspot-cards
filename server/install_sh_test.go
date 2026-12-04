package main

import (
	"os"
	"strings"
	"testing"
)

// إعدادات openNDS اللي لازم install.sh يحطها، وإلا المدة بتطول 60 مرة
// أو المشترك بيتقطع وهو قاعد ساكت وعنده رصيد.
func TestInstallShDisablesOpenNDSTimeouts(t *testing.T) {
	b, err := os.ReadFile("../install.sh")
	if err != nil {
		t.Fatalf("مش لاقي install.sh: %v", err)
	}
	sh := string(b)
	for _, want := range []string{
		"set opennds.@opennds[0].sessiontimeout='0'",
		"set opennds.@opennds[0].authidletimeout='0'",
	} {
		if !strings.Contains(sh, want) {
			t.Fatalf("install.sh ناقص سطر: %s", want)
		}
	}
	// preauthidletimeout (قبل الدخول) سايبينه زي ما هو — لو حد حطّه صفر
	// العملاء غير المسجلين هيفضلوا في الجدول للأبد.
	if strings.Contains(sh, "set opennds.@opennds[0].preauthidletimeout") {
		t.Fatal("install.sh غيّر preauthidletimeout — المفروض يفضل على الافتراضي")
	}
}

// الأسماء لازم تكون أسماء UCI الحقيقية اللي openNDS بيقراها من conf.c،
// لأن أي اسم غلط بيتحط في الملف ومفيش حاجة بتقراه.
func TestOpenNDSOptionNames(t *testing.T) {
	b, err := os.ReadFile("../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	sh := string(b)
	for _, bad := range []string{"auth_idle_timeout", "session_timeout", "preauth_idle_timeout"} {
		if strings.Contains(sh, bad) {
			t.Fatalf("install.sh فيه اسم option مش بتاع openNDS: %s", bad)
		}
	}
}
