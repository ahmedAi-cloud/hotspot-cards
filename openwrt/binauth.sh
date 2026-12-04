#!/bin/sh
# BinAuth بتاع نظام الكروت — بيتحمّل (source) من binauth_log.sh بتاع openNDS.
#
# مهم: السكربت ده مبيخرجش (exit) أبداً، ومبيندهش ndsctl.
# openNDS بيمسك قفل ndsctl وقت النداء، فأي خروج أو نداء هنا بيوقف التوثيق كله.
# الطريقة الصحيحة: نحدد المتغيرات اللي binauth_log.sh بيرجعها لـ openNDS:
#   sessiontimeout  upload_rate  download_rate  upload_quota  download_quota
#
# الـ custom بييجي من صفحة الدخول بالشكل:
#   hc1|code|upload_rate|download_rate|upload_quota|download_quota|session_min
# وopenNDS بيعمله url-encode قبل ما يبعته (بيبقى hc1%7C...)، فبنفك الترميز الأول.

# logger مش مضمون في كل بيئة — لو مش موجود منكسرش
hc_log() {
	if command -v logger >/dev/null 2>&1; then
		logger -t hotspotd-binauth "$*"
	fi
}

HC_RAW=""
for hc_a in "$@"; do
	case "$hc_a" in
	*hc1*) HC_RAW="$hc_a" ;;
	esac
done

if [ -z "$HC_RAW" ]; then
	hc_log "مفيش custom من صفحة الكروت — من غير حدود"
else
	HC_DEC=$(printf '%s' "$HC_RAW" | sed -e 's/%7[cC]/|/g' -e 's/%7[bB]/;/g')
	HC_CODE=$(printf '%s' "$HC_DEC" | cut -d'|' -f2)
	HC_UP=$(printf '%s' "$HC_DEC" | cut -d'|' -f3)
	HC_DOWN=$(printf '%s' "$HC_DEC" | cut -d'|' -f4)
	HC_UPQ=$(printf '%s' "$HC_DEC" | cut -d'|' -f5)
	HC_DNQ=$(printf '%s' "$HC_DEC" | cut -d'|' -f6)
	HC_SESS=$(printf '%s' "$HC_DEC" | cut -d'|' -f7)

	case "$HC_CODE" in
	"" | *[!0-9A-Za-z]*)
		# كود غريب: منسيبش الحدود فاضية بالغلط، بس بنسجل
		hc_log "custom غير مفهوم: $HC_DEC"
		;;
	*)
		# الأرقام بس هي اللي بناخدها
		hc_num() { case "$1" in "" | *[!0-9]*) echo 0 ;; *) echo "$1" ;; esac }
		HC_UP=$(hc_num "$HC_UP")
		HC_DOWN=$(hc_num "$HC_DOWN")
		HC_UPQ=$(hc_num "$HC_UPQ")
		HC_DNQ=$(hc_num "$HC_DNQ")
		HC_SESS=$(hc_num "$HC_SESS")

		# دي المتغيرات اللي binauth_log.sh بياخدها ويرجعها لـ openNDS.
		# بنحددها كلها حتى لو صفر: الصفر عند openNDS معناه "من غير حد"،
		# ولو سيبناها فاضية ممكن openNDS يطبّق الحد الافتراضي من الإعدادات على كارت مفتوح.
		sessiontimeout="$HC_SESS"
		upload_rate="$HC_UP"
		download_rate="$HC_DOWN"
		upload_quota="$HC_UPQ"
		download_quota="$HC_DNQ"

		hc_log "كارت $HC_CODE — تحميل $HC_DOWN كيلوبت/ث، رفع $HC_UP كيلوبت/ث، داتا $HC_DNQ/$HC_UPQ كيلوبايت، جلسة $HC_SESS دقيقة"
		;;
	esac
fi

# مفيش exit — بنرجع لـ binauth_log.sh عشان يكمّل شغله
:
