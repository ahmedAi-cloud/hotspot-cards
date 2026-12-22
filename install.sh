#!/bin/sh
# تسطيب نظام الكروت (hotspotd + openNDS) على راوتر OpenWrt
# شغّله على الراوتر نفسه عبر SSH وأنت root:
#   sh install.sh
# أو من جهازك:
#   ssh root@192.168.1.1 'sh -s' < install.sh
set -e

REPO="ahmedAi-cloud/hotspot-cards"
BASE="https://github.com/$REPO/releases/latest/download"
DIR="/etc/hotspotd"
CONF="$DIR/hotspotd.conf"
INIT="/etc/init.d/hotspotd"
PROG="/usr/bin/hotspotd"

say() { printf '\033[1;32m==>\033[0m %s\n' "$1"; }
warn() { printf '\033[1;33m[!]\033[0m %s\n' "$1" >&2; }
die() { printf '\033[1;31m[x]\033[0m %s\n' "$1" >&2; exit 1; }

# busybox على OpenWrt مفيهاش أمر install (ده من coreutils)، فكل تسطيب ملف
# بيتم بـ cp + chmod. قبل كده كان install -m 0755 والتسطيب بيقف على
# "install: not found" في راوتر نضيف.
put() { # put MODE SRC DST
	_put_mode="$1"
	_put_src="$2"
	_put_dst="$3"
	cp -f "$_put_src" "$_put_dst" && chmod "$_put_mode" "$_put_dst"
}

# فشل في قواعد البوابة: بنوقف الخدمتين قبل الخروج، عشان مايفضلش نص بوابة شغال
# على راوتر المستخدم بيستخدمه. الرسالة بتقول الحالة الحقيقية بعد الإيقاف.
fail_gateway() {
	/etc/init.d/opennds stop >/dev/null 2>&1 || true
	/etc/init.d/hotspotd stop >/dev/null 2>&1 || true
	# disable كمان مش بس stop: الاتنين بيتعملهم enable قبل الفحص، فمن غير كده
	# البوابة الناقصة بترجع تاني لوحدها بعد أي reboot.
	/etc/init.d/opennds disable >/dev/null 2>&1 || true
	/etc/init.d/hotspotd disable >/dev/null 2>&1 || true
	warn "الخدمات اتوقفت واتشالت من التشغيل التلقائي (opennds + hotspotd). الشبكة دلوقتي راوتر عادي: مفيش بوابة ومفيش حدود."
	[ -n "$BK_TAR" ] && warn "ولو عايز ترجّع إعدادات الراوتر زي ما كانت: sh install.sh --restore-config (النسخة: $BK_TAR)"
	die "$1"
}

[ "$(id -u)" = "0" ] || die "لازم تشغله وأنت root"

# من غير sha256sum مش هنقدر نتأكد من الملف، فبنقولها من الأول بصراحة
command -v sha256sum >/dev/null 2>&1 || die "مفيش أداة sha256sum على الراوتر (busybox مش مسطّب؟). سطّبها الأول: apk add coreutils-sha256sum أو opkg install coreutils-sha256sum"

# ---------- 1أ) فحص الراوتر قبل أي تغيير + نسخة من /etc/config
# مفيش أي تعديل على الراوتر قبل ما نتأكد إن فيه مساحة وأدوات، وقبلها بناخد
# نسخة من /etc/config. أي فشل بعد كده بيطبع أمر الرجوع بالظبط.
BK_DIR="/root/hotspot-backups"
BK_TAR=""
BK_CLEAN="$BK_DIR/etc-config-clean.tar.gz"

# رجوع آمن: بنتأكد إن الملف سليم (tar tzf) وبنفك في مجلد مؤقت الأول وبعدين
# ننقل. قبل كده كان tar xzf على / مباشرة: ملف تالف أو ناقص كان بيخلّي
# /etc/config نص-مكتوب، يعني راوتر من غير شبكة.
restore_config() {
	_tar="$1"
	[ -n "$_tar" ] && [ -f "$_tar" ] || die "مفيش نسخة احتياطية أعملها رجوع"
	tar tzf "$_tar" >/dev/null 2>&1 || die "النسخة $_tar تالفة (tar tzf فشل) — مالمستش /etc/config"
	_tmp="$BK_DIR/.restore.$$"
	rm -rf "$_tmp"
	mkdir -p "$_tmp" || die "مش قادر أعمل مجلد مؤقت في $BK_DIR"
	tar xzf "$_tar" -C "$_tmp" || { rm -rf "$_tmp"; die "فك النسخة فشل"; }
	[ -d "$_tmp/etc/config" ] || { rm -rf "$_tmp"; die "النسخة مافيهاش etc/config"; }
	say "برجّع /etc/config من: $_tar"
	# الخدمتين بيتقفلوا الأول: hotspotd بيكتب في /etc/config/opennds، وأثناء
	# الفك ممكن يقرا نص ملف.
	/etc/init.d/opennds stop >/dev/null 2>&1 || true
	/etc/init.d/hotspotd stop >/dev/null 2>&1 || true
	cp -f "$_tmp"/etc/config/* /etc/config/ || { rm -rf "$_tmp"; die "نسخ الملفات على /etc/config فشل"; }
	# ملفات اتضافت بعد النسخة (opennds/hotspotd) لازم تتشال، وإلا openNDS يفضل
	# بإعدادات بوابتنا بعد الرجوع. والخدمتين بنعمللهم disable عشان مايشتغلوش
	# بعد reboot (openNDS من غير hotspotd = الكل يدخل من غير كارت أو العكس).
	for _f in opennds hotspotd; do
		[ -f "$_tmp/etc/config/$_f" ] || rm -f "/etc/config/$_f"
	done
	/etc/init.d/opennds disable >/dev/null 2>&1 || true
	/etc/init.d/hotspotd disable >/dev/null 2>&1 || true
	rm -rf "$_tmp"
	/etc/init.d/network reload >/dev/null 2>&1 || true
	/etc/init.d/dnsmasq restart >/dev/null 2>&1 || true
	say "الإعدادات رجعت زي ما كانت. opennds وhotspotd اتوقفوا واتشالوا من التشغيل التلقائي (ولو عايزهم تاني شغّل install.sh)."
}

# ---------- قفل لوحة الإدارة (8080) على جهاز واحد (داخل hotspotd)
# sh install.sh --admin-mac AA:BB:CC:DD:EE:FF   اللوحة تقبل الجهاز ده بس
# sh install.sh --admin-mac off                 رجوع لوضع الشبكة كلها (بالتوكن)
# القفل بيتعمل جوّه hotspotd نفسه (بيقارن MAC صاحب الـIP من جدول الجيران بالـMAC ده)
# مش في فايروول الراوتر: openNDS بيمرّر كل حاجة جاية من واجهة البوابة على سلسلة ndsRTR
# قبل fw4، فقواعد fw4 مابتشوفش الباكيت، وtrustedmac مش بيفتح 8080 وبيدّي إنترنت ببلاش.
# مفيش تغيير في openNDS ولا الفايروول، والاتصال من 127.0.0.1 (من الراوتر نفسه) دايمًا شغال.
# لو الـMAC غلط: SSH شغال، شغّل --admin-mac off.
ADMIN_FILE="/etc/hotspotd/admin_mac"     # قديم (v1.0.17): بنقراه ونمسحه
HCONF="/etc/hotspotd/hotspotd.conf"
valid_mac() { printf '%s' "$1" | grep -Eq '^([0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2}$'; }
conf_admin_mac() { # بيقرا ADMIN_MAC المتخزّن في ملف الإعدادات
	[ -f "$HCONF" ] || return 0
	sed -n 's/^ADMIN_MAC="\([^"]*\)"$/\1/p' "$HCONF" | head -1
}
set_conf_admin_mac() { # set_conf_admin_mac MAC|"" : بيعدّل سطر واحد في الملف
	[ -f "$HCONF" ] || die "مفيش $HCONF — سطّب الأول"
	_t="$HCONF.tmp.$$"
	grep -v '^ADMIN_MAC=' "$HCONF" > "$_t" || true
	[ -n "$1" ] && printf 'ADMIN_MAC="%s"\n' "$1" >> "$_t"
	chmod 600 "$_t"
	mv -f "$_t" "$HCONF"
}
# تنضيف أي حاجة عملها v1.0.17 (trustedmac + src_mac + شيل 8080): ده كان بيقفل اللوحة على الكل
legacy_admin_cleanup() {
	command -v uci >/dev/null 2>&1 || return 0
	# من غير شرط وجود admin_mac: الملف ممكن يكون اتمسح وtrustedmac لسه في uci
	# (= جهاز بإنترنت ببلاش). النظام ده عمره ما استخدم trustedmac غير في v1.0.17.
	_t="$(uci -q get opennds.@opennds[0].trustedmac 2>/dev/null || true)"
	if [ -n "$_t" ]; then
		uci -q delete opennds.@opennds[0].trustedmac || true
		warn "شلت trustedmac من openNDS (كان بيدّي إنترنت ببلاش): $_t"
	fi
	if [ -n "$_t" ] || [ -f "$ADMIN_FILE" ]; then
		uci -q delete firewall.hotspotd_admin.src_mac || true
		uci -q del_list opennds.@opennds[0].users_to_router="allow tcp port 8080" || true
		uci add_list opennds.@opennds[0].users_to_router="allow tcp port 8080"
		uci commit opennds
		uci commit firewall
		warn "شلت إعدادات v1.0.17 القديمة. القفل بقى جوّه hotspotd."
	fi
	rm -f "$ADMIN_FILE"
}

# install.sh --restore-config: رجوع سريع من غير تسطيب
case "$1" in
	--admin-mac)
		[ -n "$2" ] || die "اكتب الـMAC أو off: sh install.sh --admin-mac AA:BB:CC:DD:EE:FF"
		[ "$2" = "off" ] || valid_mac "$2" || die "شكل الـMAC غلط: $2 (المطلوب AA:BB:CC:DD:EE:FF)"
		if [ "$2" = "off" ]; then
			set_conf_admin_mac ""
			say "قفل الإدارة اتشال: اللوحة مفتوحة لأي جهاز على الشبكة (بالتوكن)."
		else
			set_conf_admin_mac "$(printf '%s' "$2" | tr 'a-f' 'A-F')"
			say "اللوحة (8080) هتقبل الجهاز ده بس: $2. لازم يكون على نفس شبكة الراوتر مباشرة (من غير راوتر تاني في النص)."
		fi
		legacy_admin_cleanup
		/etc/init.d/hotspotd restart >/dev/null 2>&1 || warn "ما قدرتش أعيد تشغيل hotspotd — شغّل: /etc/init.d/hotspotd restart"
		exit 0
		;;
	--restore-config)
		if [ -f "$BK_DIR/last.txt" ]; then
			restore_config "$(cat "$BK_DIR/last.txt")"
		elif [ -f "$BK_CLEAN" ]; then
			restore_config "$BK_CLEAN"
		else
			die "مفيش نسخة سابقة في $BK_DIR"
		fi
		exit 0
		;;
esac

# مساحة على / — البرنامج ~8 ميجا، وأقل من 20 ميجا فاضي = خطر
_avail_kb="$(df -k / 2>/dev/null | awk 'NR==2{print $4}')"
case "$_avail_kb" in ''|*[!0-9]*) _avail_kb=0 ;; esac
[ "$_avail_kb" -ge 20480 ] || die "المساحة الفاضية على الراوتر ${_avail_kb}KB بس، ومحتاجين 20 ميجا على الأقل. امسح ملفات أو وسّع التخزين وجرب تاني"
say "المساحة الفاضية: $((_avail_kb/1024)) ميجا ✓"

for _cmd in uci nft tar; do
	command -v "$_cmd" >/dev/null 2>&1 || die "مفيش أداة $_cmd على الراوتر — لازم تكون نسخة OpenWrt كاملة (uci وnft وtar موجودين افتراضيًا)"
done
command -v apk >/dev/null 2>&1 || command -v opkg >/dev/null 2>&1 || die "مفيش apk ولا opkg — الراوتر ده مش OpenWrt؟"

mkdir -p "$BK_DIR" || die "مش قادر أعمل $BK_DIR"
BK_TAR="$BK_DIR/etc-config-$(date +%Y%m%d-%H%M%S).tar.gz"
if tar czf "$BK_TAR" /etc/config 2>/dev/null; then
	# أول نسخة نضيفة بتتحفظ باسم ثابت ومابيتكتبش عليها تاني: لو السكربت اتشغّل
	# كذا مرة والإعدادات اتغيّرت في النص، النسخة الأصلية تفضل موجودة.
	[ -f "$BK_CLEAN" ] || cp -f "$BK_TAR" "$BK_CLEAN" 2>/dev/null || true
	printf '%s\n' "$BK_TAR" > "$BK_DIR/last.txt"
	# السكربت نفسه بيتنسخ في مجلد النسخ: الرجوع محتاج install.sh، والأصلي ممكن
	# يكون في /tmp (متمسوح بعد reboot) أو كان بيتقرا من stdin.
	if [ -f "$0" ] && [ "$0" != "sh" ] && [ "$0" != "-sh" ]; then
		cp -f "$0" "$BK_DIR/install.sh" 2>/dev/null || true
	fi
	# وملف رجوع مستقل، بيشتغل لوحده من غير install.sh خالص
	cat > "$BK_DIR/restore.sh" <<'EOS'
#!/bin/sh
# رجوع لإعدادات الراوتر من آخر نسخة (مستقل: مش محتاج install.sh)
set -e
D=/root/hotspot-backups
T=""
[ -f "$D/last.txt" ] && T="$(cat "$D/last.txt")"
[ -n "$T" ] && [ -f "$T" ] || T="$D/etc-config-clean.tar.gz"
[ -f "$T" ] || { echo "مفيش نسخة في $D"; exit 1; }
tar tzf "$T" >/dev/null 2>&1 || { echo "النسخة تالفة: $T"; exit 1; }
TMP="$D/.restore.$$"
rm -rf "$TMP"; mkdir -p "$TMP"
tar xzf "$T" -C "$TMP"
[ -d "$TMP/etc/config" ] || { rm -rf "$TMP"; echo "النسخة مافيهاش etc/config"; exit 1; }
/etc/init.d/opennds stop 2>/dev/null || true
/etc/init.d/hotspotd stop 2>/dev/null || true
cp -f "$TMP"/etc/config/* /etc/config/
for f in opennds hotspotd; do [ -f "$TMP/etc/config/$f" ] || rm -f "/etc/config/$f"; done
/etc/init.d/opennds disable 2>/dev/null || true
/etc/init.d/hotspotd disable 2>/dev/null || true
rm -rf "$TMP"
/etc/init.d/network reload 2>/dev/null || true
/etc/init.d/dnsmasq restart 2>/dev/null || true
echo "الإعدادات رجعت من $T"
EOS
	chmod +x "$BK_DIR/restore.sh" 2>/dev/null || true
	say "نسخة من /etc/config: $BK_TAR (للرجوع: sh install.sh --restore-config أو sh $BK_DIR/restore.sh)"
else
	warn "معرفتش آخد نسخة من /etc/config — أكمل بس من غير شبكة أمان للإعدادات"
	BK_TAR=""
fi

# ---------- 1) معرفة نوع المعالج وتحميل الملف المناسب
case "$(uname -m)" in
	x86_64|amd64)  ASSET="hotspotd-linux-amd64" ;;
	aarch64|arm64) ASSET="hotspotd-linux-arm64" ;;
	armv7l|armv7)  ASSET="hotspotd-linux-armv7" ;;
	*) die "معالج غير معروف: $(uname -m)" ;;
esac
say "المعالج: $(uname -m) — الملف: $ASSET"

# --- fetch-block: fetch وresolve_script (الاختبار بيشغّلهم) ---
fetch() { # fetch URL OUTFILE
	if command -v uclient-fetch >/dev/null 2>&1; then
		uclient-fetch -q -O "$2" "$1"
	elif command -v wget >/dev/null 2>&1; then
		wget -q -O "$2" "$1"
	elif command -v curl >/dev/null 2>&1; then
		curl -fsSL -o "$2" "$1"
	else
		die "مفيش أداة تحميل (uclient-fetch/wget/curl)"
	fi
}

# resolve_script NAME LOCAL: بيرجّع مسار السكربت — اللي جنب install.sh الأول،
# وبعدين بينزّله من نفس الـ release. البصمة بتتحقق لو موجودة في SHA256SUMS.
resolve_script() {
	_name="$1"
	_local="$2"
	if [ -f "$_local" ]; then
		printf '%s' "$_local"
		return 0
	fi
	_tmp="/tmp/$_name.$$"
	say "بننزّل $_name من GitHub…" >&2
	fetch "$BASE/$_name" "$_tmp" || return 1
	[ -s "$_tmp" ] || return 1
	_sums="/tmp/hotspotd-sums.$$"
	if fetch "$BASE/SHA256SUMS" "$_sums" 2>/dev/null; then
		_want="$(grep " $_name\$" "$_sums" | awk '{print $1}')"
		if [ -n "$_want" ]; then
			_got="$(sha256sum "$_tmp" | awk '{print $1}')"
			if [ "$_got" != "$_want" ]; then
				warn "بصمة $_name مش مطابقة — مش هسطّبه"
				rm -f "$_tmp" "$_sums"
				return 1
			fi
		else
			warn "مفيش بصمة لـ $_name في SHA256SUMS — مش هسطّب ملف مش متأكد منه"
			rm -f "$_tmp" "$_sums"
			return 1
		fi
		rm -f "$_sums"
	else
		warn "مش قادر أنزّل SHA256SUMS — مش هسطّب $_name من غير تحقق"
		rm -f "$_tmp"
		return 1
	fi
	printf '%s' "$_tmp"
	return 0
}
# --- fetch-block end ---

SRC="$1"
if [ -n "$SRC" ] && [ -f "$SRC" ]; then
	say "بنستخدم الملف اللي معاك: $SRC"
	put 0755 "$SRC" "$PROG"
else
	TMP="/tmp/hotspotd.$$"
	SUMS="/tmp/hotspotd-sums.$$"
	say "بنحمّل البرنامج من GitHub…"
	fetch "$BASE/$ASSET" "$TMP" || die "التحميل فشل. نزّل $ASSET من صفحة Releases وانقله بـ scp وشغّل: sh install.sh /tmp/$ASSET"
	[ -s "$TMP" ] || die "الملف نزل فاضي"
	# التحقق من البصمة: الملف لازم يطابق اللي في SHA256SUMS من نفس الإصدار
	fetch "$BASE/SHA256SUMS" "$SUMS" || die "مش قادر أنزّل SHA256SUMS — مش هسطّب ملف مش متأكد منه"
	WANT="$(grep " $ASSET\$" "$SUMS" | awk '{print $1}')"
	[ -n "$WANT" ] || die "مفيش بصمة لـ $ASSET في SHA256SUMS"
	GOT="$(sha256sum "$TMP" | awk '{print $1}')"
	[ "$GOT" = "$WANT" ] || die "البصمة مش مطابقة! المتوقع $WANT والموجود $GOT — مش هسطّب الملف ده"
	say "البصمة سليمة ✓"
	put 0755 "$TMP" "$PROG"
	rm -f "$TMP" "$SUMS"
fi
say "البرنامج اتسطب في $PROG"

# ---------- 1ب) سكربتات openwrt: binauth.sh وhotspotd.init
# لو مش موجودين جنب install.sh بننزّلهم من نفس الـ release، فاللي بينزّل ملف
# واحد بس (install.sh) بياخد تسطيب كامل من غير ملفات زيادة. من غير binauth.sh
# الحدود مش بتتطبق من أول لحظة، وده مش تحذير عادي — بنوقف التسطيب.
BINAUTH_SRC="$(resolve_script binauth.sh "$(dirname "$0")/openwrt/binauth.sh")" || BINAUTH_SRC=""
# راوتر من غير إنترنت: لو النسخة مسطبة خلاص بنستخدمها بدل ما نوقف التسطيب
if [ -z "$BINAUTH_SRC" ] && [ -f "$DIR/binauth.sh" ]; then
	BINAUTH_SRC="$DIR/binauth.sh"
	say "مش قادر أنزّل binauth.sh — هستخدم النسخة المسطبة على الراوتر"
fi
if [ -z "$BINAUTH_SRC" ]; then
	die "مش لاقي binauth.sh ولا قدرت أنزّله. نزّله من صفحة Releases وحطه في مجلد openwrt جنب install.sh، أو شغّل install.sh من النسخة الكاملة (Source code zip). من غير السكربت ده الحدود مش بتتطبق من أول لحظة."
fi
INIT_SRC="$(resolve_script hotspotd.init "$(dirname "$0")/openwrt/hotspotd.init")" || INIT_SRC=""
if [ -z "$INIT_SRC" ] && [ -f "$INIT" ]; then
	INIT_SRC="$INIT"
	say "مش قادر أنزّل hotspotd.init — هستخدم النسخة المسطبة على الراوتر"
fi

# ---------- 2) openNDS
if ! command -v ndsctl >/dev/null 2>&1 && [ ! -x /usr/sbin/ndsctl ]; then
	say "بنسطّب openNDS…"
	if command -v apk >/dev/null 2>&1; then
		apk update >/dev/null 2>&1 || true
		apk add opennds || die "تسطيب opennds فشل — جرّب: apk update && apk add opennds"
	elif command -v opkg >/dev/null 2>&1; then
		opkg update >/dev/null 2>&1 || true
		opkg install opennds || die "تسطيب opennds فشل — جرّب: opkg update && opkg install opennds"
	else
		die "مش لاقي apk ولا opkg"
	fi
fi
NDSCTL_BIN="/usr/sbin/ndsctl"
[ -x "$NDSCTL_BIN" ] || NDSCTL_BIN="$(command -v ndsctl || echo /usr/sbin/ndsctl)"
say "openNDS موجود: $NDSCTL_BIN"

# ---------- 2ب) dnsmasq-full
# openNDS بيحط قائمة walledgarden في dnsmasq عن طريق nftset. dnsmasq العادي في
# OpenWrt مش مبني بدعم nftset، فبيفشل بـ "Unable to configure walledgarden"
# و"Dnsmasq reload failed" — وساعتها العملاء بيفضلوا Preauthenticated وبياخدوا
# إنترنت كامل. فبنستبدله بـ dnsmasq-full.
dnsmasq_has_nftset() {
	# فحص الملف نفسه: command -v بيقرا من hash cache بتاع الـshell، وممكن يقول
	# "موجود" لملف اتشال أو اتستبدل في نفس التشغيل.
	_d="/usr/sbin/dnsmasq"
	[ -x "$_d" ] || _d="$(command -v dnsmasq 2>/dev/null || true)"
	[ -n "$_d" ] && [ -x "$_d" ] || return 1
	"$_d" --version 2>/dev/null | grep -qi "nftset"
}
dnsmasq_full_installed() {
	if command -v apk >/dev/null 2>&1; then
		apk info -e dnsmasq-full >/dev/null 2>&1
		return $?
	fi
	if command -v opkg >/dev/null 2>&1; then
		opkg list-installed 2>/dev/null | grep -q "^dnsmasq-full "
		return $?
	fi
	return 1
}
if dnsmasq_full_installed && dnsmasq_has_nftset; then
	say "dnsmasq-full موجود وفيه nftset"
else
	say "بنسطّب dnsmasq-full (openNDS محتاجه للـ walledgarden)…"
	# الفهرس ممكن يكون فاضي أو قديم على راوتر متسطّب من زمان، وapk/opkg بيقف وقتها
	# برسالة "package not found" مش واضحة.
	# ومهم: مابنشيلش dnsmasq قبل ما نلاقي بديل مسطّب. لو التسطيب فشل بعد الإزالة،
	# الراوتر بيقعد من غير DHCP/DNS والشبكة كلها بتقع. فبنحاول نستبدل الأول، والإزالة
	# بقت خطة تانية، ولو الاتنين فشلوا بنرجّع dnsmasq القديم ونكمل بتحذير.
	_pkg_try=""
	if command -v apk >/dev/null 2>&1; then
		apk update >/dev/null 2>&1 || true
		# بننزّل الباكدج الأول قبل أي إزالة: لو الإزالة نجحت والتسطيب فشل، الباكدج
		# موجود محليًا ونقدر نرجّع dnsmasq من غير ما نحتاج نت أو فهرس شغال.
		rm -rf /tmp/dnsfix && mkdir -p /tmp/dnsfix
		apk fetch -o /tmp/dnsfix dnsmasq-full >/dev/null 2>&1 || true
		apk fetch -o /tmp/dnsfix dnsmasq >/dev/null 2>&1 || true
		# dnsmasq-full و dnsmasq بيتعارضوا في نفس الملفات، فالإضافة الأول بتفشل
		# تقريبًا دايمًا — الإزالة بعدين إضافة هي المسار الحقيقي.
		apk del dnsmasq >/dev/null 2>&1 || true
		apk add dnsmasq-full >/dev/null 2>&1 || _pkg_try=1
		if [ "$_pkg_try" = "1" ]; then
			apk add --allow-untrusted /tmp/dnsfix/dnsmasq-full*.apk >/dev/null 2>&1 || _pkg_try=2
		fi
		if [ "$_pkg_try" = "2" ]; then
			apk add dnsmasq >/dev/null 2>&1 || apk add --allow-untrusted /tmp/dnsfix/dnsmasq-[0-9]*.apk >/dev/null 2>&1 || true
			[ -x /usr/sbin/dnsmasq ] || [ -x /usr/bin/dnsmasq ] || die "الراوتر بقى من غير dnsmasq: تسطيب dnsmasq-full فشل والرجوع لـ dnsmasq كمان فشل. الشبكة (DNS/DHCP) واقفة. صلّحها من console الراوتر: apk update && apk add dnsmasq (أو opkg install dnsmasq) وبعدين أعد تشغيل install.sh"
			warn "تسطيب dnsmasq-full فشل — رجّعت dnsmasq العادي عشان الشبكة تفضل شغالة. جرّب: apk update && apk add dnsmasq-full"
		fi
	elif command -v opkg >/dev/null 2>&1; then
		opkg update >/dev/null 2>&1 || true
		rm -rf /tmp/dnsfix && mkdir -p /tmp/dnsfix
		opkg download dnsmasq-full -d /tmp/dnsfix >/dev/null 2>&1 || true
		opkg download dnsmasq -d /tmp/dnsfix >/dev/null 2>&1 || true
		opkg remove dnsmasq >/dev/null 2>&1 || true
		opkg install dnsmasq-full >/dev/null 2>&1 || _pkg_try=1
		if [ "$_pkg_try" = "1" ]; then
			opkg install /tmp/dnsfix/dnsmasq-full*.ipk >/dev/null 2>&1 || _pkg_try=2
		fi
		if [ "$_pkg_try" = "2" ]; then
			opkg install dnsmasq >/dev/null 2>&1 || opkg install /tmp/dnsfix/dnsmasq_*.ipk >/dev/null 2>&1 || true
			[ -x /usr/sbin/dnsmasq ] || [ -x /usr/bin/dnsmasq ] || die "الراوتر بقى من غير dnsmasq: تسطيب dnsmasq-full فشل والرجوع لـ dnsmasq كمان فشل. الشبكة (DNS/DHCP) واقفة. صلّحها من console الراوتر: opkg update && opkg install dnsmasq وبعدين أعد تشغيل install.sh"
			warn "تسطيب dnsmasq-full فشل — رجّعت dnsmasq العادي عشان الشبكة تفضل شغالة. جرّب: opkg update && opkg install dnsmasq-full"
		fi
	else
		die "مش لاقي apk ولا opkg"
	fi
	/etc/init.d/dnsmasq restart >/dev/null 2>&1 || true
	sleep 1
	if ! dnsmasq_has_nftset; then
		warn "dnsmasq الحالي مش فيه nftset — openNDS مش هيقدر يظبط walledgarden، والفحص في القسم 7 هيقول لو ده حصل فعلًا. سطّب dnsmasq-full يدويًا لو عايز تتأكد."
	else
		say "dnsmasq-full اتسطّب وفيه nftset ✓"
	fi
fi

# ---------- 3) كلمة السر
mkdir -p "$DIR"
if [ -f "$CONF" ]; then
	. "$CONF"
	TOKEN="${TOKEN:-}"
	say "لقيت تسطيب قديم — بنحافظ على الكروت وكلمة السر"
fi
if [ -z "${TOKEN:-}" ]; then
	if [ -x /usr/bin/openssl ]; then
		TOKEN="$(openssl rand -hex 12)"
	elif command -v od >/dev/null 2>&1; then
		TOKEN="$(head -c 12 /dev/urandom | od -An -tx1 | tr -d ' \n')"
	else
		TOKEN="$(head -c 12 /dev/urandom | md5sum | cut -c1-24)"
	fi
fi
[ -n "$TOKEN" ] || die "مش قادر أولّد كلمة سر"

# ---------- 4) إعدادات الخدمة
LAN_IP="$(uci -q get network.lan.ipaddr || echo 192.168.1.1)"
case "$LAN_IP" in
	*/*) LAN_IP="${LAN_IP%%/*}" ;;
esac
[ -n "$LAN_IP" ] || LAN_IP="192.168.1.1"
# faskey: بناخده من إعدادات openNDS لو موجود، وإلا بنولّد واحد جديد
FASKEY_OLD="$(uci -q get opennds.@opennds[0].faskey || true)"
if [ -n "$FASKEY_OLD" ]; then
	FASKEY="$FASKEY_OLD"
else
	FASKEY="$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')"
fi
# قفل الإدارة على جهاز: القيمة الصالحة من المتغير أولًا، ولو غلط بنتجاهله ونفضل
# على القيمة المتخزنة (مش بنفتح اللوحة لكل الناس)، وبعدها نقرا اللي من v1.0.17.
_ADM_SAVED="$(conf_admin_mac)"
[ -n "$_ADM_SAVED" ] || _ADM_SAVED="$(cat "$ADMIN_FILE" 2>/dev/null || true)"
if [ -n "${ADMIN_MAC:-}" ]; then
	if valid_mac "$ADMIN_MAC"; then
		_ADM="$(printf '%s' "$ADMIN_MAC" | tr 'a-f' 'A-F')"
	else
		warn "ADMIN_MAC شكله غلط ($ADMIN_MAC) — اتجاهلته وفضلت على القيمة المتخزنة: ${_ADM_SAVED:-مفيش}"
		_ADM="$_ADM_SAVED"
	fi
else
	_ADM="$_ADM_SAVED"
fi
valid_mac "$_ADM" || _ADM=""
# بورت صفحة الدخول (FAS). متغير واحد عشان مايتعارضش بين uci والفحص
FAS_PORT=2080
API_PORT=8080
say "عنوان الواجهة: $LAN_IP:$API_PORT"

cat > "$CONF" <<EOF
API_ADDR="$LAN_IP:$API_PORT"
FAS_ADDR=":$FAS_PORT"
DB_PATH="$DIR/cards.db.json"
NDSCTL="$NDSCTL_BIN"
POLL_SECS="20"
FASKEY="$FASKEY"
EOF
[ -n "$_ADM" ] && printf 'ADMIN_MAC="%s"\n' "$_ADM" >> "$CONF"
# RECONNECT: صفحة المتبقي في كل reconnect (on/off). بنحافظ على القيمة اللي
# المستخدم حطها لو أعاد التسطيب، والافتراضي off.
_RECONN="$(sed -n 's/^RECONNECT="\([^"]*\)"$/\1/p' "$HCONF" 2>/dev/null | head -1)"
[ -n "$_RECONN" ] || _RECONN="off"
printf 'RECONNECT="%s"\n' "$_RECONN" >> "$CONF"
chmod 600 "$CONF"
printf '%s' "$TOKEN" > "$DIR/token"
chmod 600 "$DIR/token"

if [ -n "$INIT_SRC" ] && [ "$INIT_SRC" != "$INIT" ]; then
	put 0755 "$INIT_SRC" "$INIT"
	case "$INIT_SRC" in /tmp/*) rm -f "$INIT_SRC" ;; esac
else
	warn "ملف التشغيل مش جنب السكربت ولا نزل من GitHub — بنكتبه من الأول"
	cat > "$INIT" <<'INITEOF'
#!/bin/sh /etc/rc.common
START=95
STOP=10
USE_PROCD=1
PROG=/usr/bin/hotspotd
CONF=/etc/hotspotd/hotspotd.conf
start_service() {
	[ -x "$PROG" ] || return 1
	[ -f "$CONF" ] || return 1
	. "$CONF"
	procd_open_instance
	procd_set_param command "$PROG" -api "${API_ADDR:-:8080}" -fas "${FAS_ADDR:-:2080}" \
		-db "${DB_PATH:-/etc/hotspotd/cards.db.json}" -ndsctl "${NDSCTL:-/usr/sbin/ndsctl}" \
		-poll "${POLL_SECS:-20}" -token-file "${TOKEN_FILE:-/etc/hotspotd/token}" \
		-admin-mac "${ADMIN_MAC:-}" -reconnect "${RECONNECT:-off}"
	procd_set_param respawn 3600 5 0
	procd_set_param stdout 1
	procd_set_param stderr 1
	procd_close_instance
}
INITEOF
	chmod 0755 "$INIT"
fi

# ---------- 5) إعدادات openNDS
GW_IF="$(uci -q get network.lan.device || uci -q get network.lan.ifname || echo br-lan)"
say "واجهة الشبكة الداخلية: $GW_IF"

# sessiontimeout='0': openNDS بيقارن الرقم اللي إحنا بنبعته بـ 60 × sessiontimeout،
# ولو القيمتين متساويين بيسيب قيمة session_end اللي طلعت من النداء — وممكن تكون
# مضروبة في 60 لو فيه ملف cid فيه الماك (src/auth.c:480-489) — بدل ما يكتب اللي
# إحنا بعتاه (src/http_microhttpd.c:697-704). الافتراضي 1440 دقيقة = 86400 ثانية،
# وده بالظبط مدة كارت اليوم، فالكارت ده كان ممكن يطول 60 مرة. صفر بيخلي
# المقارنة مستحيلة فالكتابة بتحصل دايمًا.
# authidletimeout='0': الافتراضي 120 دقيقة، يعني مشترك قاعد ساكت ساعتين بيتقطع
# وعنده رصيد لسه (src/auth.c:841، idle_deauth). صفر بيلغي القطع بالخمول.
# preauthidletimeout (30 دقيقة قبل الدخول) سايبينه زي ما هو.
uci -q batch <<EOF
set opennds.@opennds[0].enabled='1'
set opennds.@opennds[0].gatewayinterface='$GW_IF'
set opennds.@opennds[0].gatewayname='Hotspot'
set opennds.@opennds[0].fasport='$FAS_PORT'
set opennds.@opennds[0].faspath='/fas'
set opennds.@opennds[0].fas_secure_enabled='1'
set opennds.@opennds[0].faskey='$FASKEY'
set opennds.@opennds[0].auto_run='1'
set opennds.@opennds[0].allow_preemptive_authentication='1'
set opennds.@opennds[0].login_option_enabled='0'
set opennds.@opennds[0].authdir='opennds_auth'
set opennds.@opennds[0].gatewayfqdn='disable'
set opennds.@opennds[0].sessiontimeout='0'
set opennds.@opennds[0].authidletimeout='0'
commit opennds
EOF

# ---------- 5ب) السماح للبورتين من الشبكة الداخلية
# openNDS بيقفل كل حاجة على الراوتر ما عدا خدمات التشغيل، وآخر سلسلة ndsRTR رفض.
# لازم نسمح بحاجتين: 8080 لوحة الإدارة، و2080 صفحة الدخول نفسها.
# openNDS بيضيف سماح للـ fasport لوحده بس بشرط fasremotefqdn == gatewayfqdn
# (src/fw_iptables.c:463)، وإحنا حاطين gatewayfqdn='disable' وfasremotefqdn='disabled'،
# فالشرط مش بيتحقق والعميل بياخد ERR_CONNECTION_REFUSED على صفحة الدخول.
# ماينفعش نحل ده بـ fasremotefqdn='disable': ساعتها openNDS بيحاول يعمل resolve
# للدومين "disable" (fw_iptables.c:401) وبيعطل. فالسماح لازم يكون من ناحيتنا.
for _port in $API_PORT $FAS_PORT; do
	if ! uci -q get opennds.@opennds[0].users_to_router 2>/dev/null | grep -q "port $_port"; then
		uci add_list opennds.@opennds[0].users_to_router="allow tcp port $_port"
		uci commit opennds
	fi
done

# قاعدة الفايروول: البورت 8080 من الشبكة الداخلية بس، ولو حطيت MAC الجهاز بيتقفل عليه
uci -q batch <<EOF
delete firewall.hotspotd_admin
set firewall.hotspotd_admin=rule
set firewall.hotspotd_admin.name='hotspot-cards admin'
set firewall.hotspotd_admin.src='lan'
set firewall.hotspotd_admin.proto='tcp'
set firewall.hotspotd_admin.dest_port='8080'
set firewall.hotspotd_admin.target='ACCEPT'
commit firewall
EOF
legacy_admin_cleanup
if [ -n "$_ADM" ]; then
	say "لوحة الإدارة (8080) مقفولة على جهاز واحد جوّه hotspotd: $_ADM"
else
	warn "لوحة الإدارة (8080) مفتوحة لأي جهاز على الشبكة وبـHTTP عادي (محمية بالتوكن). قبل عملاء حقيقيين اقفلها على جهازك: sh install.sh --admin-mac AA:BB:CC:DD:EE:FF (ولو غلطت: --admin-mac off)"
fi

# --- binauth-place: مكان سكربت BinAuth حسب نسخة openNDS ---
# 11.x: binauth_log.sh بيقرا uci custombinauth، ولو فاضي بيرجع للمسار الثابت.
# 10.x (اللي جاي مع 25.12 من routing feed): المسار الثابت مكتوب جوه السكربت
# نفسه (custombinauthpath="/usr/lib/opennds/custombinauth.sh") ومفيش خيار uci أصلاً.
opennds_version() {
	if command -v apk >/dev/null 2>&1; then
		_v="$(apk info opennds 2>/dev/null | sed -n 's/^opennds-\([0-9][0-9.]*\)-r[0-9].*/\1/p' | head -1)"
		if [ -n "$_v" ]; then
			printf '%s' "$_v"
			return 0
		fi
	fi
	if command -v opkg >/dev/null 2>&1; then
		_v="$(opkg list-installed opennds 2>/dev/null | awk 'NR==1{print $3}' | sed -e 's/-r[0-9].*$//' -e 's/-[0-9].*$//')"
		if [ -n "$_v" ]; then
			printf '%s' "$_v"
			return 0
		fi
	fi
	printf '%s' ""
}

binauth_place() { # binauth_place MASTER ROOT → "VERSION MECH FIXEDPATH"
	_master="$1"
	_root="$2"
	_fixed="$_root/usr/lib/opennds/custombinauth.sh"
	_log=""
	for _c in "$_root/usr/lib/opennds/binauth_log.sh" "$_root/usr/lib/opennds/binauth_log"; do
		if [ -f "$_c" ]; then
			_log="$_c"
			break
		fi
	done
	_ver="$(opennds_version)"
	_mech="uci"
	case "$_ver" in
	10.* | 9.* | 8.*) _mech="fixed" ;;
	"")
		if [ -n "$_log" ] && grep -q "custombinauthpath" "$_log" 2>/dev/null; then
			_mech="fixed"
		fi
		;;
	esac
	# بنحط نسخة على المسار الثابت دايماً: 10.x مش بيقرا غيره، و11.x بيرجع له لو uci فاضي
	mkdir -p "$_root/usr/lib/opennds" 2>/dev/null || true
	_copy="ok"
	if cp -f "$_master" "$_fixed" 2>/dev/null; then
		chmod 0755 "$_fixed" 2>/dev/null || true
	fi
	if [ ! -f "$_fixed" ]; then
		_copy="fail"
	fi
	printf '%s %s %s %s' "${_ver:-unknown}" "$_mech" "$_copy" "$_fixed"
}
# --- binauth-place end ---

# BinAuth: بيتأكد إن الجلسة جاية من صفحتنا ويسجل الحدود.
BINAUTH_LOG=""
for c in /usr/lib/opennds/binauth_log.sh /usr/lib/opennds/binauth_log; do
	if [ -x "$c" ]; then
		BINAUTH_LOG="$c"
		break
	fi
done
if [ "$BINAUTH_SRC" != "$DIR/binauth.sh" ]; then
	put 0755 "$BINAUTH_SRC" "$DIR/binauth.sh"
fi
case "$BINAUTH_SRC" in /tmp/*) rm -f "$BINAUTH_SRC" ;; esac
BINAUTH_INFO="$(binauth_place "$DIR/binauth.sh" "")"
BINAUTH_VER="${BINAUTH_INFO%% *}"
BINAUTH_REST="${BINAUTH_INFO#* }"
BINAUTH_MECH="${BINAUTH_REST%% *}"
BINAUTH_REST="${BINAUTH_REST#* }"
BINAUTH_COPY="${BINAUTH_REST%% *}"
BINAUTH_FIXED="${BINAUTH_REST#* }"
if [ "$BINAUTH_COPY" != "ok" ]; then
	if [ "$BINAUTH_MECH" = "fixed" ]; then
		die "مش قادر أحط نسخة من binauth.sh على $BINAUTH_FIXED — النسخة دي من openNDS مش هتلاقي السكربت، يعني مفيش حدود من أول لحظة. اتأكد إن /usr/lib/opennds موجود وقابل للكتابة."
	fi
	warn "مش قادر أحط نسخة على $BINAUTH_FIXED — openNDS 11.x هيستخدم $DIR/binauth.sh عن طريق uci، بس لو رجع للمسار الثابت مش هيلاقي حاجة"
fi
if [ -n "$BINAUTH_LOG" ]; then
	uci -q set opennds.@opennds[0].binauth="$BINAUTH_LOG"
fi
# الخيار ده بيستخدمه 11.x؛ 10.x بيتجاهله وبيقرا المسار الثابت
uci -q set opennds.@opennds[0].custombinauth="$DIR/binauth.sh"
uci -q commit opennds
say "BinAuth: openNDS $BINAUTH_VER — الميكانيزم: $BINAUTH_MECH"
say "  الأصل: $DIR/binauth.sh | نسخة على: $BINAUTH_FIXED"
if command -v logger >/dev/null 2>&1; then
	logger -t hotspotd-install "BinAuth: openNDS $BINAUTH_VER mech=$BINAUTH_MECH master=$DIR/binauth.sh fixed=$BINAUTH_FIXED"
fi
if [ -z "$BINAUTH_LOG" ]; then
	warn "مش لاقي binauth_log.sh بتاع openNDS — الحدود هتتطبق بالـ ndsctl بس، مش من أول لحظة"
fi

# التسريع لازم يبقى مقفول وإلا السرعة والحدود مش هتتحكم
uci -q set firewall.@defaults[0].flow_offloading='0'
uci -q set firewall.@defaults[0].flow_offloading_hw='0'
uci -q commit firewall
/etc/init.d/firewall reload >/dev/null 2>&1 || true

# ---------- 6) تشغيل
/etc/init.d/hotspotd enable
/etc/init.d/hotspotd restart
/etc/init.d/opennds enable
/etc/init.d/opennds restart
sleep 3

# ---------- 7) تأكيد إن البوابة بتمنع فعلًا
# لو openNDS فشل في walledgarden، العملاء بيفضلوا Preauthenticated وبياخدوا
# إنترنت كامل — يعني الكروت كلها بلا معنى. بنوقف ونقول السبب بدل ما نسيبها مفتوحة.
if logread 2>/dev/null | tail -300 | grep -qE "Unable to configure walledgarden|Dnsmasq reload failed"; then
	fail_gateway "openNDS فشل في إعداد walledgarden (شوف: logread | grep -i walledgarden). من غيرها العملاء بياخدوا إنترنت قبل تسجيل الكارت. اتأكد إن dnsmasq-full مسطّب: apk info -e dnsmasq-full && dnsmasq --version | grep nftset — وبعدين /etc/init.d/opennds restart"
fi
say "walledgarden اتظبط — البوابة بتمنع غير المسجلين ✓"

# اللوج بيقول إن مفيش رسالة فشل. الفحص اللي بعد كده بيبص على القواعد نفسها في الكيرنل.
# عائلة الجدول بتختلف حسب نسخة openNDS: 11.x بتعمل inet nds_filter، و10.x (اللي جوه
# OpenWrt 25.12) بتعمل ip nds_filter — وأسماء السلاسل واحدة في النسختين.
# مفيش iptables ومفيش ss على 25.12، فالفحص كله بـ nft.
NF=""
if command -v nft >/dev/null 2>&1; then
	if nft list table inet nds_filter >/dev/null 2>&1; then
		NF="inet"
	elif nft list table ip nds_filter >/dev/null 2>&1; then
		NF="ip"
	fi
fi

if [ -n "$NF" ]; then
	# set الـ walledgarden openNDS بيعمله بعد ما يقوم، فبنستنى لحد 20 ثانية
	_tries=0
	while [ "$_tries" -lt 20 ]; do
		if nft list set "$NF" nds_filter walledgarden >/dev/null 2>&1; then
			break
		fi
		_tries=$((_tries + 1))
		sleep 1
	done
	if ! nft list set "$NF" nds_filter walledgarden >/dev/null 2>&1; then
		warn "openNDS ماعملش set الـ walledgarden في nft ($NF nds_filter) — شوف: logread | grep -i walledgarden وnft list table $NF nds_filter"
	fi
	if ! nft list chain "$NF" nds_filter ndsNET 2>/dev/null | grep -q "@walledgarden"; then
		warn "مفيش قاعدة سماح للـ walledgarden في ndsNET — المواقع المسموحة قبل الدخول مش هتشتغل (صفحة الدخول على الراوتر مش متأثرة)"
	fi
	nft list chain "$NF" nds_filter ndsNET 2>/dev/null | grep -q "reject" || fail_gateway "ndsNET مفيهاش قاعدة رفض في الآخر — يعني عميل مش مسجل بياخد إنترنت كامل. شوف: nft list chain $NF nds_filter ndsNET"
	nft list chain "$NF" nds_filter ndsRTR 2>/dev/null | grep -q "$FAS_PORT" || fail_gateway "البورت $FAS_PORT (صفحة الدخول) مش مسموح من العميل للراوتر — الموبايل هيقول ERR_CONNECTION_REFUSED. شوف: nft list chain $NF nds_filter ndsRTR وتأكد: uci get opennds.@opennds[0].users_to_router"
	# openNDS بيضيف أساسيات users_to_router لوحده (udp 53/67 وtcp 22/443) قبل قواعدنا —
	# create_client_ruleset في libopennds.sh (أرقام السطور بتتغير بين النسخ، فبنسمي الدالة). بنتأكد إنها
	# وصلت فعلًا لـ ndsRTR، لأن السلسلة آخرها رفض: من غيرها SSH/DNS/DHCP على الراوتر بيتقفلوا.
	# كل بورت لازم يكون عليه قاعدة accept فعلية: grep على "dport 22" لوحده بيعدّي
	# حتى لو القاعدة drop/reject لنفس البورت. 11.x بتحط tcp 53 كمان، فبنقبل أي
	# بروتوكول على 53.
	_chain="$(nft list chain "$NF" nds_filter ndsRTR 2>/dev/null)"
	_missing=""
	for _p in 22 53 67 443; do
		printf '%s\n' "$_chain" | grep "dport $_p " | grep -q "accept" || _missing="$_missing $_p"
	done
	[ -z "$_missing" ] || warn "السماح الأساسي مش ظاهر في ndsRTR:$_missing — لو SSH أو DNS أو DHCP على الراوتر اتقفلوا، ده السبب. شوف: nft list chain $NF nds_filter ndsRTR"
	say "قواعد البوابة في nft ($NF nds_filter): ndsNET آخرها رفض، والبورت $FAS_PORT مسموح للراوتر ✓"
else
	warn "مفيش جدول nft اسمه nds_filter (لا inet ولا ip) — openNDS يمكن مش شغال. شوف: nft list tables وlogread | tail -50"
fi

echo
say "خلصنا ✅"
cat <<EOF

  عنوان البرنامج في تطبيق ويندوز:
      http://$LAN_IP:8080

  كلمة السر (انسخها في التطبيق):
      $TOKEN

  صفحة دخول العميل بقت شغالة على نفس الراوتر.
  لو حابب تتأكد من الحالة:
      /etc/init.d/hotspotd status
      logread | grep hotspotd | tail -20

EOF
