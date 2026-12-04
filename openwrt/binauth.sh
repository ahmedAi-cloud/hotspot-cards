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
# وصفحتنا بتبعته base64url (زي أمثلة openNDS الرسمية)، وopenNDS بيعمل عليه
# url-encode قبل ما يبعته هنا. فبنفك الترميزين، وبنقبل الخام كمان للاحتياط.

# logger مش مضمون في كل بيئة — لو مش موجود منكسرش
hc_log() {
	if command -v logger >/dev/null 2>&1; then
		logger -t hotspotd-binauth "$*"
	fi
}

# فك ترميز الـ URL اللي openNDS بيعمله على الـ custom
hc_urldecode() {
	printf '%s' "$1" | sed \
		-e 's/%7[cC]/|/g' \
		-e 's/%7[bB]/;/g' \
		-e 's/%2[Bb]/+/g' \
		-e 's/%2[Ff]/\//g' \
		-e 's/%3[Dd]/=/g' \
		-e 's/%20/ /g'
}

# فك base64 / base64url (من غير padding)
hc_b64decode() {
	hc_b64_s=$(printf '%s' "$1" | sed -e 's/-/+/g' -e 's/_/\//g')
	case $((${#hc_b64_s} % 4)) in
	2) hc_b64_s="${hc_b64_s}==" ;;
	3) hc_b64_s="${hc_b64_s}=" ;;
	esac
	printf '%s' "$hc_b64_s" | base64 -d 2>/dev/null
}

# مكان الـ custom: $7 في نداء auth_client، و$8 في باقي النداءات.
# (ده ترتيب binauth_log.sh نفسه؛ وبنشوف الاتنين وبعدهم أي باراميتر تاني)
hc_try() {
	hc_t=$(hc_urldecode "$1")
	case "$hc_t" in
	*hc1*) HC_DEC="$hc_t"; return 0 ;;
	esac
	hc_t2=$(hc_b64decode "$hc_t")
	case "$hc_t2" in
	*hc1*) HC_DEC="$hc_t2"; return 0 ;;
	esac
	return 1
}

HC_DEC=""
hc_try "$7" || hc_try "$8" || {
	for hc_a in "$@"; do
		hc_try "$hc_a" && break
	done
}

if [ -z "$HC_DEC" ]; then
	hc_log "مفيش custom مفهوم من صفحة الكروت — الجلسة من غير حدود"
else
	HC_CODE=$(printf '%s' "$HC_DEC" | cut -d'|' -f2)
	HC_UP=$(printf '%s' "$HC_DEC" | cut -d'|' -f3)
	HC_DOWN=$(printf '%s' "$HC_DEC" | cut -d'|' -f4)
	HC_UPQ=$(printf '%s' "$HC_DEC" | cut -d'|' -f5)
	HC_DNQ=$(printf '%s' "$HC_DEC" | cut -d'|' -f6)
	HC_SESS=$(printf '%s' "$HC_DEC" | cut -d'|' -f7)

	# الكروت القديمة المستوردة بتيجي بشرطة (8YAN-PSY9)، فبنشيل الشرطة قبل الفحص
	HC_CODE_CHECK=$(printf '%s' "$HC_CODE" | tr -d '-')
	case "$HC_CODE_CHECK" in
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
		# openNDS 10.x بيقرا الاسم ده (session_length) و11.x بيقرا sessiontimeout.
		# بنحط الاتنين عشان نفس السكربت يشتغل على النسختين.
		session_length="$HC_SESS"
		upload_rate="$HC_UP"
		download_rate="$HC_DOWN"
		upload_quota="$HC_UPQ"
		download_quota="$HC_DNQ"

		hc_log "كارت $HC_CODE — تحميل $HC_DOWN كيلوبت/ث، رفع $HC_UP كيلوبت/ث، داتا $HC_DNQ/$HC_UPQ كيلوبايت، جلسة $HC_SESS ثانية"
		;;
	esac
fi

# مفيش exit — بنرجع لـ binauth_log.sh عشان يكمّل شغله
:
