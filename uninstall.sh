#!/bin/sh
# إزالة نظام الكروت (بيسيب قاعدة الكروت في مكانها)
set -e
[ "$(id -u)" = "0" ] || { echo "لازم root"; exit 1; }
/etc/init.d/hotspotd stop 2>/dev/null || true
/etc/init.d/hotspotd disable 2>/dev/null || true
rm -f /etc/init.d/hotspotd /usr/bin/hotspotd
uci -q delete opennds.@opennds[0].fasport
uci -q delete opennds.@opennds[0].faspath
uci -q delete opennds.@opennds[0].fas_secure_enabled
uci -q delete opennds.@opennds[0].faskey
uci -q delete opennds.@opennds[0].users_to_router
uci -q commit opennds || true
# رجّع التسريع لأصله (المسيح كان مقفول في التسطيب)
uci -q delete firewall.@defaults[0].flow_offloading || true
uci -q delete firewall.@defaults[0].flow_offloading_hw || true
uci -q delete firewall.hotspotd_admin || true
uci -q commit firewall || true
/etc/init.d/firewall reload >/dev/null 2>&1 || true
/etc/init.d/opennds restart 2>/dev/null || true
echo "اتشال. الكروت لسه في /etc/hotspotd/cards.db.json — امسحها لو مش محتاجها."
