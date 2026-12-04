#!/bin/sh
# بديل وهمي لـ `ip` عشان التست يشتغل من غير راوتر.
# بيدعم: ip neigh show <ip>  و  ip -4 neigh show <ip>
# بيرد زي: 192.168.1.20 dev br-lan lladdr AA:BB:CC:DD:EE:FF REACHABLE
MAP="${STUB_NEIGH_FILE:-/tmp/stub/neigh.txt}"
has_neigh=""
ip=""
for a in "$@"; do
	[ "$a" = "neigh" ] && has_neigh=1
	case "$a" in
	-*) ;;
	show) ;;
	*) ip="$a" ;;
	esac
done
[ -n "$has_neigh" ] || exit 0
[ -n "$ip" ] || exit 0
mac=$(awk -v ip="$ip" '$1==ip {print $2; exit}' "$MAP" 2>/dev/null)
[ -n "$mac" ] && echo "$ip dev br-lan lladdr $mac REACHABLE"
exit 0
