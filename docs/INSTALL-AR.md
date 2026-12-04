# إعدادات openNDS اللي النظام بيعتمد عليها

الملف ده لكل خيار في openNDS بنعتمد عليه: قيمته عندنا، مكان قراءته في كود openNDS
(الإصدار v11.2.0 اللي بييجي مع OpenWrt 25.12)، إيه اللي بيحصل لو مش متظبط،
وأمر تتأكد بيه على الراوتر نفسه.

الهدف: محدش يفترض إن خيار شغال. كل سطر هنا اتقرأ في السورس، وكل سطر ليه أمر تحقق.

## 1. خيارات openNDS (UCI)

| الخيار | اللي بنحطه | openNDS بيقراه في | لو مش متظبط |
|---|---|---|---|
| `enabled` | `1` | `src/conf.c:305` | openNDS بيقوم مقفول |
| `auto_run` | `1` | `src/conf.c:196` | openNDS بيفضل نايم: مفيش بوابة ولا فايروول، الافتراضي `0` |
| `gatewayinterface` | واجهة LAN من `network.lan.device` (غالباً `br-lan`) | `src/conf.c:347` | مفيش واجهة يمسك عليها، والبورتال مش بيقوم |
| `gatewayname` | `Hotspot` | `src/conf.c:334` | اسم بيظهر للعميل بس |
| `gatewayfqdn` | `disable` | `src/conf.c:345` | لو سيبتها فاضية، `gatewayurl` و JSON الـ captive بيطلعوا `http://` من غير عنوان (`src/http_microhttpd.c:810`) |
| `faskey` | مفتاح عشوائي 32 بايت | `src/conf.c:349` | من غيره `rhid` = sha256(hid+faskey) مش هيتحسب، والتحويل لـ openNDS هيرجع 403 |
| `authdir` | `opennds_auth` | `src/conf.c:352` (الافتراضي `DEFAULT_AUTHDIR`) | **openNDS 11 مش بيبعت `authdir` في البلوب خالص**؛ الاعتماد على وجوده في البلوب معناه إن التحويل مش بيحصل والمسار الأساسي بيقع على ndsctl. الخدمة كمان بتقع على نفس الافتراضي لو البلوب ناقص |
| `fasport` | `2080` | `src/conf.c:399` | البورتال بيحول على 443 ومش هيلاقي خدمتنا |
| `faspath` | `/fas` | `src/conf.c:360` | openNDS بيبعت على `/` |
| `fas_secure_enabled` | `1` | `src/conf.c:406` | المستوى 1 هو اللي بيبعت البلوب base64 بـ `hid` + `gatewayaddress` |
| `login_option_enabled` | `0` | `src/conf.c:400` | الافتراضي `1` = openNDS يستخدم شاشة الدخول بتاعته مش FAS بتاعنا |
| `allow_preemptive_authentication` | `1` | `src/conf.c:404` | إعادة توثيق تلقائي للجهاز المعروف |
| `users_to_router` | `allow tcp port 8080` | `src/main.c:937` | openNDS بيقفل كل حاجة على الراوتر، فلوحة الإدارة مش هتوصل |
| `custombinauth` | `/etc/hotspotd/binauth.sh` | `src/conf.c:359` | الحدود مش هتتطبق من أول لحظة |
| `binauth` | `/usr/lib/opennds/binauth_log.sh` | **مهمل في v11**: `src/conf.c:357` بيقول deprecated والكود بيثبته على `DEFAULT_BINAUTH` | في v10 كان لازم يتظبط. بنسيبه متظبط عشان الإصدارات القديمة، ومش بيضر الجديد |

## 2. سلسلة BinAuth (اللي بتخلي الحدود توصل فعلاً)

1. openNDS بيقرا `custom` من الرابط اللي العميل جاي منه (`src/http_microhttpd.c:172`)،
   بيعمل عليه url-encode، وبيبعت `binauth_log.sh` بنداء `auth_client`
   (المعاملات: method, mac, redir, useragent, ip, token, custom — `src/http_microhttpd.c:196`).
2. `binauth_log.sh` بيحمّل سكربتنا من `custombinauth` (سطر 296-303) — بشرط `exitlevel = 0`.
3. سكربتنا بيفك url-encode وبعدها base64url، ويحدد الخمسة متغيرات:
   `sessiontimeout upload_rate download_rate upload_quota download_quota`.
4. `binauth_log.sh` بيطبعهم على stdout (سطر 340)، وopenNDS بيقراهم بـ
   `sscanf("%d %llu %llu %llu %llu")` (`src/http_microhttpd.c:213`) وبيحفظهم للجلسة.
5. **ممنوع** أي `exit` أو نداء `ndsctl` جوه سكربت BinAuth: openNDS ماسك قفل ndsctl
   وقت النداء (`src/http_microhttpd.c:205`)، وأي خروج معناه رفض الدخول.

## 3. الفايروول

| القاعدة | اللي بنعمله | ليه |
|---|---|---|
| `firewall.@defaults[0].flow_offloading` | `0` | التسريع بيتخطى عدّاد البايتات، فالحدود والسرعة مش بتتحكم |
| `firewall.@defaults[0].flow_offloading_hw` | `0` | نفس السبب |
| `firewall.hotspotd_admin` | allow tcp 8080 من `lan` | لوحة الإدارة؛ ممكن تقفلها على MAC واحد بـ `ADMIN_MAC` |

## 4. أوامر التحقق على الراوتر

```sh
# 1) الخيارات كلها مرة واحدة
uci show opennds

# 2) أهم تلاتة
uci get opennds.@opennds[0].auto_run              # لازم 1
uci get opennds.@opennds[0].authdir               # لازم opennds_auth
uci get opennds.@opennds[0].custombinauth         # لازم /etc/hotspotd/binauth.sh

# 3) openNDS شغال وماسك الواجهة
ndsctl status | head -20

# 4) BinAuth بينده فعلاً (بعد ما حد يدخل بكارت)
logread | grep hotspotd-binauth
# لازم تشوف سطر فيه: كارت 12345678 — تحميل ... كيلوبت/ث

# 5) الحدود اتسجلت على الجلسة
cat /tmp/ndscids/* 2>/dev/null | grep -E "sessiontimeout|upload_rate|download_rate|upload_quota|download_quota"

# 6) الفايروول
uci get firewall.@defaults[0].flow_offloading      # لازم 0
nft list ruleset 2>/dev/null | grep -c 8080        # أو: iptables -S | grep 8080

# 7) التحقق من الجيران (البند اللي بيمنع انتحال MAC)
ip -4 neigh show | head
```

## 5. اختبار سريع بعد التسطيب

1. ادخل بكارت من الموبايل.
2. `logread | grep hotspotd-binauth` → لازم يبان الكود والحدود.
3. جرّب سرعة (speedtest) → لازم تقف عند سرعة الباقة، مش سرعة الخط.
4. استهلك لحد نهاية الكوتة → الجهاز لازم يتفصل، والكارت يبان `used` في اللوحة.

## 6. حاجات لسه محتاجة تأكيد على راوتر حقيقي

- إن openNDS 25.12 بيقبل `tok` + `redir` + `custom` في نفس الرابط ويثقّي الجهاز من غير ndsctl.
- إن `ip neigh` بيشوف الجهاز اللي لسه اتصل (فيه إعادة محاولة ~2 ثانية قبل الرفض).
- إن السرعة الفعلية بتتطبق على الراوتر (نظرياً بتتظبط من `upload_rate`/`download_rate` في الجلسة).

## 7. مدة الجلسة: بالثواني ولا بالدقايق؟ (تم التحقق من السورس)

openNDS عنده مسارين بياخدوا نفس الرقم بوحدتين مختلفتين، وده اللي ممكن يخلي كارت
1440 دقيقة يموت بعد 24 دقيقة لو الوحدة غلط:

| المسار | الملف والسطر | الوحدة |
|---|---|---|
| `do_binauth` — اللي بيشتغل وقت توثيق العميل من صفحتنا (authdir) | `src/http_microhttpd.c:627` (`seconds = 60 * sessiontimeout`) و`695-712` (`client->session_end = session_start + seconds`) | **ثواني** — الرقم بيتحط زي ما هو |
| `auth_change_state` — بيقرا القيم من ملف cid بتاع ThemeSpec | `src/auth.c:480` (`sessionseconds_binauth = 60 * q_session`) | **دقايق** — بيضرب في 60 |

إحنا مش بنستخدم ThemeSpec: ملفات `ndscids/*` بتتكتب من سكربتات ThemeSpec
(`libopennds.sh` أوامر `write`/`parse`)، و`binauth_log.sh` بيكتب `binauth_quotas=1`
في ملف cid **لو لقى ملف cid للجهاز** (سطر 344-355). من غير ThemeSpec مفيش ملف،
فـ`get_quotas_by_mac` بيرجع `0 0 0 0 0`، والمسار التاني مبيدخلش أصلاً.

**الخلاصة: بنبعت الثواني.** ولو جهاز فيه ملف cid لأي سبب، openNDS هيضرب الرقم في 60
(يعني وقت أطول)، وده مغطى بضمان من عندنا: الـ poll بيقفل الجلسة عند `LimitSec`
الحقيقي بتاعها (`store.go` في `ApplyUsage`)، فمستحيل حد ياخد وقت أطول من كارتـه.

## 8. عميل موثّق من غير جلسة (السباق)

لو openNDS وثّق جهاز ومفيش جلسة عندنا ليه (يعني توثيق من بره صفحتنا — مثلاً حد
عمل POST من غير ما يتبع التحويل واستنى الجلسة تقفل، وبعدين فتح رابط التوثيق)،
الـ poll بيقطعه فوراً (`reconcile` / `dropOrphan` في `server/reconcile.go`)
وبيسجل سطر في اللوج. من غير كده الجهاز بيدخل من غير ما نعدّ استهلاكه،
يعني إنترنت مجاني بكارت واحد على أجهزة كتير.

## 9. التوكن في config.json — إيه اللي بيحميه فعلاً

- التوكن متشفر بمفتاح مشتق من الجهاز (MachineGuid على ويندوز، `/etc/machine-id` على لينكس)
  والملف صلاحياته 0600 على لينكس.
- ده **بيحمي الملف**: اللي يلاقي `config.json` لوحده (نسخة على فلاشة، باك أب،
  مشاركة مجلد) مش هيقرا التوكن، والملف مش بينفع على جهاز تاني.
- ده **مش حماية للجهاز**: أي برنامج بيشتغل على نفس الجهاز بنفس المستخدم يقدر
  يقرا الملف ويشتغل بالتوكن، وأي حد على الشبكة المحلية يقدر يشوف ترافيك HTTP
  لأن لوحة الإدارة بتكلم الراوتر على `http://` مش `https://`. الحل الحقيقي:
  شبكة موثوقة، وHTTPS أو VPN لو الإدارة من بره، وDPAPI على ويندوز (لسه مش معمول
  لأن محتاج اختبار على ويندوز حقيقي).
