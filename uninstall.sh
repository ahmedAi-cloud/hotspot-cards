#!/bin/sh
# إزالة نظام الكروت (بيسيب قاعدة الكروت في مكانها)
set -e
[ "$(id -u)" = "0" ] || { echo "لازم root"; exit 1; }
/etc/init.d/hotspotd stop 2>/dev/null || true
/etc/init.d/hotspotd disable 2>/dev/null || true
rm -f /etc/init.d/hotspotd /usr/bin/hotspotd
# سكربت BinAuth لازم يتمسح، وإلا openNDS هيفضل يرفض أي دخول بعده
rm -f /etc/hotspotd/binauth.sh /etc/hotspotd/token
# النسخة اللي openNDS 10.x بيقراها — لو سيبتها بيفضل يحمّلها بعد الإزالة
rm -f /usr/lib/opennds/custombinauth.sh
uci -q delete opennds.@opennds[0].fasport
uci -q delete opennds.@opennds[0].faspath
uci -q delete opennds.@opennds[0].fas_secure_enabled
uci -q delete opennds.@opennds[0].faskey
uci -q delete opennds.@opennds[0].users_to_router
# trustedmac (من v1.0.17): كان بيدّي إنترنت ببلاش، فبنشيله. بس ممكن حد يكون حاطه
# بإيده قبل التسطيب — فبنطبع القيمة اللي اتشالت عشان يرجّعها لو محتاجها.
_TM="$(uci -q get opennds.@opennds[0].trustedmac 2>/dev/null || true)"
if [ -n "$_TM" ]; then
	echo "تحذير: trustedmac كان متسجل في openNDS بالقيمة: $_TM"
	echo "  بيتشال دلوقتي، لأنه بيدّي إنترنت من غير كارت لأجهزة معينة."
	echo "  لو انت اللي حاططه بإيدك قبل التسطيب، رجّعه بالأمر ده:"
	echo "  uci set opennds.@opennds[0].trustedmac='$_TM' && uci commit opennds && /etc/init.d/opennds restart"
fi
uci -q delete opennds.@opennds[0].trustedmac
uci -q delete opennds.@opennds[0].custombinauth
# binauth نفسه منمسحوش: ده بتاع openNDS الأصلي. بنرجّعه لأصله بس لو كنا غيّرناه
if [ -x /usr/lib/opennds/binauth_log.sh ]; then
	uci -q set opennds.@opennds[0].binauth='/usr/lib/opennds/binauth_log.sh'
fi
uci -q commit opennds || true
# رجّع التسريع لأصله (المسيح كان مقفول في التسطيب)
uci -q delete firewall.@defaults[0].flow_offloading || true
uci -q delete firewall.@defaults[0].flow_offloading_hw || true
uci -q delete firewall.hotspotd_admin || true
uci -q commit firewall || true
/etc/init.d/firewall reload >/dev/null 2>&1 || true
/etc/init.d/opennds restart 2>/dev/null || true
echo "اتشال. الكروت لسه في /etc/hotspotd/cards.db.json — امسحها لو مش محتاجها."
