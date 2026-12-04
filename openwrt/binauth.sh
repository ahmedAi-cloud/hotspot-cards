#!/bin/sh
# BinAuth بتاع نظام الكروت.
# openNDS بينده السكربت ده مع كل محاولة توثيق، وبيوصله الـ custom string
# اللي صفحة الدخول (FAS) بتبعته: hc1|<code>|<up>|<down>|<upquota>|<downquota>
#
# الشغل هنا: نتأكد إن الجلسة جاية من صفحتنا (فيها custom بالشكل الصح)،
# ونسجل الحدود في اللوج. السرعة والكميات openNDS بيطبّقها من نفس الـ custom
# اللي جاي في الـ redirect من صفحة الدخول.
#
# الخروج بكود 0 = اسمح، وأي كود تاني = ارفض.

CUSTOM=""
for a in "$@"; do
	case "$a" in
	hc1\|*) CUSTOM="$a" ;;
	esac
done

if [ -z "$CUSTOM" ]; then
	logger -t hotspotd-binauth "رفض: مفيش custom من صفحة الكروت (args: $*)"
	exit 1
fi

CODE=$(echo "$CUSTOM" | cut -d'|' -f2)
UP=$(echo "$CUSTOM" | cut -d'|' -f3)
DOWN=$(echo "$CUSTOM" | cut -d'|' -f4)
UPQ=$(echo "$CUSTOM" | cut -d'|' -f5)
DNQ=$(echo "$CUSTOM" | cut -d'|' -f6)

if [ -z "$CODE" ]; then
	logger -t hotspotd-binauth "رفض: custom مفيهوش كود ($CUSTOM)"
	exit 1
fi

logger -t hotspotd-binauth "قبول كارت $CODE — سرعة $DOWN/$UP كيلوبت، داتا $DNQ/$UPQ كيلوبايت"
exit 0
