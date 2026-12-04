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

// ملف واحد بس (install.sh) لازم يكفي: سكربتات openwrt بتنزل من الـ release
func TestInstallShFetchesOpenwrtScripts(t *testing.T) {
	b, err := os.ReadFile("../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	sh := string(b)
	for _, want := range []string{
		"resolve_script binauth.sh",
		"resolve_script hotspotd.init",
		"$BASE/$_name",
	} {
		if !strings.Contains(sh, want) {
			t.Fatalf("install.sh مش بينزّل السكربتات: ناقص %q", want)
		}
	}
	// من غير binauth.sh الحدود مش بتتطبق — ممنوع يعدي بتحذير
	if strings.Contains(sh, "BinAuth مش هيتسطّب") {
		t.Fatal("install.sh لسه بيعدي من غير BinAuth بتحذير")
	}
	if !strings.Contains(sh, "مش لاقي binauth.sh") {
		t.Fatal("install.sh مش بيوقف لو binauth.sh مش موجود")
	}
}

// الـ release لازم ينشر السكربتات مع البصمات، وإلا التحميل في التست اللي فوق هيفشل
func TestWorkflowPublishesOpenwrtScripts(t *testing.T) {
	b, err := os.ReadFile("../.github/workflows/build.yml")
	if err != nil {
		t.Fatal(err)
	}
	wf := string(b)
	for _, want := range []string{
		"openwrt/binauth.sh openwrt/hotspotd.init dist/",
		"binauth.sh hotspotd.init > SHA256SUMS",
	} {
		if !strings.Contains(wf, want) {
			t.Fatalf("الـ workflow مش بينشر السكربتات: ناقص %q", want)
		}
	}
}

// openNDS محتاج dnsmasq-full للـ walledgarden، ولازم التسطيب يوقف لو ده ناقص
func TestInstallShRequiresDNSMasqFull(t *testing.T) {
	b, err := os.ReadFile("../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	sh := string(b)
	for _, want := range []string{
		"apk add dnsmasq-full",
		"opkg install dnsmasq-full",
		"dnsmasq_has_nftset",
		"nftset",
		"Unable to configure walledgarden",
		"Dnsmasq reload failed",
	} {
		if !strings.Contains(sh, want) {
			t.Fatalf("install.sh ناقص: %q", want)
		}
	}
	// الفهرس لازم يتحدّث قبل تسطيب dnsmasq-full، وإلا apk/opkg بيقف بـ package not found
	if !strings.Contains(sh, "apk update") || !strings.Contains(sh, "opkg update") {
		t.Fatal("install.sh مش بيعمل update للفهرس قبل تسطيب dnsmasq-full")
	}
	// ممنوع إزالة dnsmasq قبل ما نلاقي بديل: لو التسطيب فشل بعد الإزالة،
	// الراوتر بيقعد من غير DHCP/DNS والشبكة كلها بتقع
	for _, want := range []string{
		"apk add dnsmasq-full >/dev/null 2>&1 || _pkg_try=1", // المحاولة الأولى من غير إزالة
		"apk del dnsmasq",                                     // خطة تانية لو الاستبدال المباشر فشل
		"apk add dnsmasq >/dev/null 2>&1 || true",             // رجوع dnsmasq العادي لو فشل كل حاجة
	} {
		if !strings.Contains(sh, want) {
			t.Fatalf("install.sh ناقص: %q", want)
		}
	}
	if strings.Contains(sh, `die "تسطيب dnsmasq-full فشل`) {
		t.Fatal("install.sh لسه بيوقف بعد فشل dnsmasq-full — لازم يرجّع dnsmasq ويكمل، والفحص في القسم 7 هو اللي يوقف")
	}
}

// openNDS بيضيف أساسيات users_to_router لوحده (53/67/22/443)، ولازم الفحص يتأكد إنها
// وصلت لـ ndsRTR — من غيرها SSH/DNS/DHCP على الراوتر بيتقفلوا
func TestInstallShChecksRouterEssentials(t *testing.T) {
	b, err := os.ReadFile("../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	sh := string(b)
	for _, want := range []string{
		"for _p in 22 53 67 443; do",
		"السماح الأساسي مش ظاهر في ndsRTR",
	} {
		if !strings.Contains(sh, want) {
			t.Fatalf("install.sh ناقص: %q", want)
		}
	}
}

// لو فحص البوابة فشل، الخدمتين بيتوقفوا قبل الخروج عشان مايفضلش نص بوابة شغال
func TestInstallShStopsServicesOnGatewayFailure(t *testing.T) {
	b, err := os.ReadFile("../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	sh := string(b)
	if !strings.Contains(sh, "fail_gateway() {") {
		t.Fatal("install.sh مفيهوش fail_gateway")
	}
	if strings.Count(sh, "fail_gateway \"") < 2 {
		t.Fatal("فحص البوابة لسه بيستخدم die مباشرة بدل fail_gateway")
	}
	if !strings.Contains(sh, "/etc/init.d/opennds stop") || !strings.Contains(sh, "/etc/init.d/hotspotd stop") {
		t.Fatal("fail_gateway مش بيوقف الخدمتين")
	}
}

// الفحص بعد التسطيب لازم يبص على قواعد البوابة نفسها، مش على اللوج بس:
// لو ndsNET مفيهاش رفض، العميل اللي مش مسجل بياخد إنترنت كامل.
// وعائلة الجدول لازم تتحسب: 11.x بتعمل inet nds_filter و10.x (جوه 25.12) بتعمل ip nds_filter.
func TestInstallShChecksGatewayRules(t *testing.T) {
	b, err := os.ReadFile("../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	sh := string(b)
	for _, want := range []string{
		"nft list table inet nds_filter",
		"nft list table ip nds_filter",
		`nft list chain "$NF" nds_filter ndsNET`,
		`nft list chain "$NF" nds_filter ndsRTR`,
		`nft list set "$NF" nds_filter walledgarden`,
		"@walledgarden",
	} {
		if !strings.Contains(sh, want) {
			t.Fatalf("install.sh ناقص: %q", want)
		}
	}
	// 25.12 مفيهوش iptables ولا ss، فأي فحص بيهم هيفشل على الراوتر
	for _, bad := range []string{"iptables -S", "ipset list", "ss -ltnp"} {
		if strings.Contains(sh, bad) {
			t.Fatalf("install.sh فيه %q وهو مش موجود على 25.12", bad)
		}
	}
}

// صفحة الدخول على 2080 لازم تكون مسموحة من العميل للراوتر، وإلا الموبايل
// بياخد ERR_CONNECTION_REFUSED (openNDS مش بيضيف السماح لوحده لما gatewayfqdn=disable)
func TestInstallShAllowsFASPortToRouter(t *testing.T) {
	b, err := os.ReadFile("../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	sh := string(b)
	for _, want := range []string{
		"FAS_PORT=2080",
		"add_list opennds.@opennds[0].users_to_router",
		"for _port in $API_PORT $FAS_PORT",
		`grep -q "$FAS_PORT"`,
	} {
		if !strings.Contains(sh, want) {
			t.Fatalf("install.sh ناقص: %q", want)
		}
	}
}
