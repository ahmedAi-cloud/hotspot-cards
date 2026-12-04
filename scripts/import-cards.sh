#!/bin/sh
# استيراد كروت مطبوعة قديمة (كود في كل سطر) إلى قاعدة الكروت
# الاستخدام:
#   HOTSPOT=http://127.0.0.1:8080 TOKEN=xxxx sh import-cards.sh codes.txt <profile_id> "دفعة قديمة"
set -e
FILE="$1"; PROFILE="$2"; NOTE="${3:-استيراد}"
[ -n "$FILE" ] && [ -n "$PROFILE" ] || {
	echo "الاستخدام: HOTSPOT=... TOKEN=... sh import-cards.sh codes.txt <profile_id> [ملاحظة]"
	exit 1
}
HOTSPOT="${HOTSPOT:-http://127.0.0.1:8080}"
: "${TOKEN:?لازم TOKEN}"
[ -f "$FILE" ] || { echo "الملف مش موجود: $FILE"; exit 1; }

CODES="$(grep -v '^[[:space:]]*$' "$FILE" | tr -d '\r' | awk 'BEGIN{printf ""} {gsub(/"/,""); printf "%s\"%s\"", (NR>1?",":""), $0}')"

BODY="$(printf '{"profile_id":"%s","note":"%s","codes":[%s]}' "$PROFILE" "$NOTE" "$CODES")"

if command -v curl >/dev/null 2>&1; then
	curl -sS -X POST "$HOTSPOT/api/cards/import" \
		-H "X-Token: $TOKEN" -H 'Content-Type: application/json' \
		-d "$BODY"
else
	echo "محتاج curl على الراوتر: apk add curl  (أو opkg install curl)"
	exit 1
fi
echo
