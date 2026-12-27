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
| `sessiontimeout` | `0` | `src/conf.c:392` (الافتراضي `1440` — `src/conf.h:78`) | الافتراضي بيساوي 86400 ثانية = مدة كارت اليوم، وده بيلغي كتابة المدة اللي بنبعتها (`src/http_microhttpd.c:702`). التفصيل في 7ج |
| `authidletimeout` | `0` | `src/conf.c:394` (الافتراضي `120` — `src/conf.h:80`) | المشترك الساكت ساعتين كان بيتقطع وعنده رصيد (`src/auth.c:841`). التفصيل في 7ج |

## 2. سلسلة BinAuth (اللي بتخلي الحدود توصل فعلاً)

1. openNDS بيقرا `custom` من الرابط اللي العميل جاي منه (`src/http_microhttpd.c:172`)،
   بيعمل عليه url-encode، وبيبعت `binauth_log.sh` بنداء `auth_client`
   (المعاملات: method, mac, redir, useragent, ip, token, custom — `src/http_microhttpd.c:196`).
2. `binauth_log.sh` بيحمّل سكربتنا من `custombinauth` (سطر 296-303) — بشرط `exitlevel = 0`.
3. سكربتنا بيفك url-encode بس (مش base64) ويحدد الخمسة متغيرات:
   `sessiontimeout upload_rate download_rate upload_quota download_quota`.
   كنا ببعت الـcustom base64url زي أمثلة openNDS الرسمية، لكن فك الـbase64
   جوه binauth.sh بينده الأمر الخارجي `base64 -d`، ومش كل صورة OpenWrt فيه
   الأمر ده مثبّت — لو مفقود، الفك بيفشل بصمت وbinauth.sh مبيلاقي حدود يطبّقها
   (العميل بيتوثّق بسرعة كاملة من غير أي limit). بنبعته خام دلوقتي عشان
   binauth.sh ميعتمدش على أمر برّه ممكن ميكونش موجود.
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
uci get opennds.@opennds[0].sessiontimeout        # لازم 0 (7ج)
uci get opennds.@opennds[0].authidletimeout       # لازم 0 (7ج)
ls -l /etc/hotspotd/binauth.sh                    # لازم موجود وقابل للتنفيذ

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
| `do_binauth` — اللي بيشتغل وقت توثيق العميل من صفحتنا (authdir) | `src/http_microhttpd.c:231` (`sscanf(msg, "%d ...")`) و`613` (`seconds = 60 * sessiontimeout` كقيمة افتراضية) و`697-703` (`client->session_end = session_start + seconds`) | **ثواني** — الرقم بيتحط زي ما هو |
| `auth_change_state` — بياخد القيم من `get_quotas_by_mac` (ملف cid أو لوج) | `src/auth.c:477` (`sessionseconds_binauth = 60 * q_session`) | **دقايق** — بيضرب في 60 |

إحنا مش بنستخدم ThemeSpec: ملفات `ndscids/*` بتتكتب من سكربتات ThemeSpec
(`libopennds.sh` أوامر `write`/`parse`)، و`binauth_log.sh` بيكتب `binauth_quotas=1`
في ملف cid **لو لقى ملف cid للجهاز** (سطر 345-348). من غير ThemeSpec مفيش ملف cid.

**بس المسار التاني بيدخل من غير ملف cid كمان:** `get_quotas_by_mac` في حالة
`else` (سطر 2433-2449) بياخد آخر سطر `shutdown_deauth` لنفس الماك من
`binauthlog.log` (سطر 2435) ويقرا منه `sessiontimeout=` (سطر 2437). يعني أي جهاز
دخل قبل كده، الرقم اللي بيرجع في `q_session` هو **نفس رقمنا** — والمسار بيضرب في 60.
اللي بيمنع الأثر ده إن `http_microhttpd.c:702` بيكتب المدة اللي بعتناها بعد النداء،
وده بيحصل دايمًا لما `sessiontimeout='0'` (7ج). أول دخول لجهاز جديد بيرجع صفر
(مفيش سطر لوج، و`case` بيرجّعه 0 — سطر 2443).

**الخلاصة: بنبعت الثواني**، و`sessiontimeout='0'` عشان الكتابة تحصل دايمًا، والـ poll
بتاعنا هو المرجع: بيقفل الجلسة عند `LimitSec` الحقيقي من ساعتنا.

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

## 7ب. سلسلة النداء بالكامل: إيه اللي بيحصل للرقم اللي بنبعته (v11.2.0)

1. `binauth_log.sh` بيطبع الخمسة أرقام على stdout: `echo "$sessiontimeout $upload_rate $download_rate $upload_quota $download_quota"` — `forward_authentication_service/binauth/binauth_log.sh:340`.
2. `do_binauth` بيقراهم: `sscanf(msg, "%d %llu %llu %llu %llu", &seconds, ...)` — `src/http_microhttpd.c:231`.
3. `authenticate_client` بادي بالقيمة الافتراضية `int seconds = 60 * config->sessiontimeout` — `src/http_microhttpd.c:613` — وحاطط `client->session_end = now + seconds` قبل أي نداء — `src/http_microhttpd.c:641-645`. وبعد النداء بيكتب `client->session_end = client->session_start + seconds` — `src/http_microhttpd.c:702-703`. **هنا الرقم اللي بعتناه بيتفسر ثواني** — بشرط إن سطر 702 يتحقق (شرحه في 7ج).
4. بعدها بينده `auth_client_auth(client->id, "client_auth", custom)` — `src/http_microhttpd.c:689`.
5. `auth_client_auth` (`src/auth.c:1220`) → `auth_client_auth_nolock` (`src/auth.c:1198`) → `auth_change_state` (`src/auth.c:1211`).
6. `auth_change_state` بياخد `session_end_explicit` من العميل (`src/auth.c:435`) — وده صفر في مسارنا، لأن اللي بيحطها هو `ndsctl auth` بس (`src/ndsctl_thread.c:629`) — وبعدين بينده BinAuth تاني بنداء `client_auth` (`src/auth.c:438`).
7. بعد كده بينفذ `libopennds.sh get_quotas_by_mac "<mac>"` (`src/auth.c:448`) ويقرا الخمسة أرقام (`src/auth.c:461`).
8. `get_quotas_by_mac` بيدور على ملف cid: بيلف على `$mountpoint/ndscids/*` ويلاقي الملف اللي فيه الماك (`forward_authentication_service/libs/libopennds.sh:2403-2425`)، وبيستثني `ndsinfo` و`authmonargs` و`heartbeat` (سطر 2416)، و`preemptive_auth` مجلد مش ملف فبيتخطى.
9. لو لقى ملف cid وفيه `binauth_quotas=1` بيطبع `sessiontimeout` اللي جواه زي ما هو (سطر 2430-2431). لو ملقاش ملف cid، بيدور على آخر سطر `shutdown_deauth` لنفس الماك في `binauthlog.log` (سطر 2435) ويقرا منه الخمسة (سطر 2437-2441)، وأي قيمة مش رقم بتبقى صفر (سطر 2443-2447). الافتراضي قبل كل ده `0 0 0 0 0` (سطر 2404).
10. `src/auth.c:477` بيحوّل: `sessionseconds_binauth = q_session > 0 ? 60 * q_session : 0`، وبيستبدل `session_end` بس لو القيمة > 0 و`session_end_explicit == 0` (`src/auth.c:489`).

**الملف ده فيه إيه؟** `binauth_log.sh` هو اللي بيضيف `binauth_quotas=1` و`sessiontimeout=$sessiontimeout` في ملف الـ cid — `binauth_log.sh:345-348` — والقيمة اللي بيكتبها هي **نفس القيمة اللي سكربتنا حطها**، مفيش أي تحويل. ونفس القيمة بتتكتب في سطر اللوج `loginfo` (`binauth_log.sh:309`)، وده اللي `get_quotas_by_mac` بيقراه في حالة الـ `else`. يعني في الحالتين `q_session` = اللي إحنا بعتناه بالظبط.

**هل الملف موجود؟** في تسطيب FAS عادي (زي بتاعنا، من غير ThemeSpec) لأ: الأوامر اللي بتكتب ملفات cid موجودة في `libopennds.sh` (`write` سطر 3026، `parse` سطر 3047) ومفيش أي سكربت جوه الحزمة بينده عليهم (بحث في كل `.sh`/`.php`). الملفات المنتظمة الوحيدة في `ndscids` هي `ndsinfo`/`authmonargs`/`heartbeat`، والاتنين بيستثنوها.

**النتيجة:** الوحدة الفعلية **ثواني** (خطوة 3)، والمسار في خطوة 10 بيضرب في 60 لما `q_session > 0` — وده بيحصل لأي جهاز دخل قبل كده (حالة اللوج) أو لو فيه ملف cid. الفرق إن الكتابة في خطوة 3 بتصحح النتيجة، **إلا** في حالة واحدة: لما رقمنا يساوي `60 × sessiontimeout` بالظبط (`src/http_microhttpd.c:702`). عشان كده `sessiontimeout='0'` في `install.sh` (7ج)، وعشان كده إحنا مش معتمدين على openNDS في المدة أصلاً:

**الـ poll هو المرجع في مدة الجلسة** (`server/reconcile.go`):
- بيقيس من ساعتنا من لحظة إنشاء الجلسة: `now - sess.Start >= sess.LimitSec` → deauth + قفل الجلسة.
- وكمان `ApplyUsage` بيرجّع "خلص" لو `LimitSec` عدّى حسب عدّاد openNDS نفسه.
- الاختبار: `TestPollCutsWhenOpenNDSSessionRunsLong` — openNDS بيقول `session_start = دلوقتي` و`session_end` بعد 30 يوم، والجلسة عندنا بدأت من 70 ثانية بحد 60 → الـ poll بيعمل deauth وبيقفل الجلسة.

الاتجاه الخطر هو إن openNDS يقطع عميل بدري (60 مرة أقصر). ده مش بيحصل وطول ما إحنا بنبعت ثواني: أسوأ حالة إن الجلسة تطول عند openNDS، وإحنا بنقطعها في ميعادها.

## 7ج. `sessiontimeout='0'` و`authidletimeout='0'` — ليه بنحطهم (v11.2.0)

### 7ج-1. `sessiontimeout='0'`: عشان الكتابة اللي بتخلي المدة اللي بنبعتها تتحصل دايمًا

1. `authenticate_client` بيبدأ بـ `int seconds = 60 * config->sessiontimeout` — `src/http_microhttpd.c:613` — وبيحط `client->session_end = now + seconds` قبل أي نداء — `src/http_microhttpd.c:641-645`. يعني لو `sessiontimeout` = 1440، القيمة الافتراضية 86400 ثانية.
2. الرقم اللي بنبعته هو اللي بيحل محل `seconds` من أول لحظة: `sscanf` على رد BinAuth — `src/http_microhttpd.c:231`. (سطر 695-699 بيعالج حالة الصفر بس: لو `seconds == 0` بيرجع للقيمة الافتراضية.)
3. **الشرط الخطير:** الكتابة محكومة بـ `if (seconds != (60 * config->sessiontimeout))` — `src/http_microhttpd.c:702`. لو الرقم اللي بعتناه **يساوي بالظبط** `60 × sessiontimeout`، الكتابة بتتخطى، و`session_end` بيفضل القيمة اللي طلعت من النداء.
4. و`session_end` بعد النداء مش مضمون إنه القيمة الافتراضية: في `auth_change_state` لو فيه ملف cid فيه الماك، `sessionseconds_binauth = 60 * q_session` — `src/auth.c:480` — وبيتحط في `client->session_end` لو `> 0` و`session_end_explicit == 0` — `src/auth.c:489`. (`q_session` هو `sessiontimeout` اللي في الملف، مكتوب بنفس قيمة سكربتنا — `forward_authentication_service/binauth/binauth_log.sh:344-355`.)
5. يعني الحالة اللي بتضرب: كارت مدته 1440 دقيقة (86400 ثانية) + `sessiontimeout` على الافتراضي 1440 + `q_session > 0` — وده بيحصل لو فيه ملف cid، **أو** لأي جهاز دخل قبل كده لأن `get_quotas_by_mac` بيقرا `sessiontimeout=` من آخر سطر `shutdown_deauth` في اللوج (`libopennds.sh:2433-2449`). النتيجة: الجلسة تبقى 60 × 86400 = 60 يوم، والكتابة اللي كانت هتصححها متتخطية.
6. **الحل:** `sessiontimeout='0'` → `60 × 0 = 0`، والرقم اللي بنبعته عمره ما يساوي صفر (كل كارت له مدة، والحد الأدنى دقيقة = 60)، فالشرط في سطر 702 يتحقق دايمًا و`session_end` بيبقى `session_start + اللي بعتناه`. كمان لو حصل `seconds == 0` لأي سبب، بيبقى صفر = مفيش قطع من openNDS، والـ poll بتاعنا هو اللي بيقطع.
7. في `install.sh`: `set opennds.@opennds[0].sessiontimeout='0'` جوه بلوك الإعدادات (القسم 5).

**اسم الخيار في UCI من غير شرطة سفلية:** `sessiontimeout` — `src/conf.c:392` بيقرا `set_option_str("sessiontimeout", ...)`. أي اسم تاني (`session_timeout`) بيتكتب في `/etc/config/opennds` ومحدش بيقراه، والبرنامج بيفضل على الافتراضي من غير أي رسالة.

### 7ج-2. `authidletimeout='0'`: عشان المشترك ميتقطعش وهو قاعد ساكت

1. الافتراضي `120` دقيقة — `src/conf.h:80` — وبيتقرا في `src/conf.c:394`.
2. الحلقة بتقارن آخر نشاط: `if (auth_idle_timeout_secs > 0 && conn_state == FW_MARK_AUTHENTICATED && (last_updated + auth_idle_timeout_secs) <= now)` — `src/auth.c:841-843` — وبعدها `auth_change_state(..., FW_MARK_PREAUTHENTICATED, "idle_deauth", NULL)` — `src/auth.c:852`.
3. يعني مشترك عنده كارت يوم قعد ساعتين من غير ما يفتح حاجة (تليفون نايم، لابتوب مقفول) بيتشال من الجدول. الـ poll بعد كده بيقفل جلسته عندنا (`MarkMissing` بعد 3 دورات في `server/reconcile.go`)، فبيرجع يلاقي نفسه محتاج يدخل تاني — والوقت اللي فاضل بيضيع عليه.
4. **الحل:** `authidletimeout='0'` → الشرط `> 0` في سطر 841 مبيتحققش، فالقطع بالخمول بيتلغي. اللي بيقطع بقى: حد المدة، حد الداتا، أو قطع يدوي من اللوحة.
5. `preauthidletimeout` (قبل الدخول) سايبينه على الافتراضي `30` — `src/conf.h:79`، الشرط في `src/auth.c:737`. لو حطيناه صفر، الأجهزة اللي بتوصل الصفحة ومبتسجلش هتفضل في جدول openNDS للأبد.

### 7ج-3. الاختبارات

- `server/install_sh_test.go` — `TestInstallShDisablesOpenNDSTimeouts`: `install.sh` فيه السطرين، ومش بيلمس `preauthidletimeout`. و`TestOpenNDSOptionNames`: مفيش أسماء خيارات بأسماء غلط (`auth_idle_timeout` وأمثالها).
- `server/reconcile_test.go` — `TestDayCardSecondsNotMinutes`: كارت 1440 دقيقة → `LimitSec = 86400`، والسكربت بيطلع `86400` في أول الخمسة (ثواني مش دقايق)، والـ poll بيسيبه شغال بعد 23 ساعة وبيقطعه عند 24 ساعة بالظبط.
- `TestPollCutsWhenOpenNDSSessionRunsLong`: openNDS بيقول `session_end` بعد 30 يوم، والـ poll بيقطع عند حد الكارت الحقيقي.

## 9ب. صفحة المتبقي في كل اتصال (v1.0.38)

العميل بعد ما يكتب الكود مابقاش يهبط على الصفحة اللي كان بيحاول يفتحها. أي
توثيق من openNDS بيرجّعه على صفحة الحالة (`/status?ok=1`): المتبقي من الباقة
(جيجا) + المتبقي من الوقت + الأيام المتبقية + «انت متصل ✓» + زر «كمّل التصفح»
للصفحة الأصلية.

- **كارت شغال**: نفس الصفحة بتظهر في كل مرة، بالمتبقي الحالي.
- **كارت خلص/اتوقف/انتهت مدته**: الصفحة بتبقى بصفر + زرار «إدخال كارت جديد»
  (مش فورم فاضي ولا صفحة بيضا). الاختبار: `TestFASExhaustedCardShowsZeroAndLoginButton`.
- **reconnect**: الجهاز اللي بيرجع صفحة الدخول وعنده جلسة شغالة بيتأكد تلقائيًا
  بالباقي من الكارت (مش بالرصيد الأصلي) ويهبط على صفحة المتبقي —
  `TestFASReconnectLandsOnStatusPage`.

### `-reconnect on`: الصفحة في كل قفل/فتح واي فاي

openNDS بيسيب الجهاز موثّق في جدوله بعد ما يقفل الواي فاي ويفتحه (خصوصًا مع
`authidletimeout='0'`)، فمفيش تحويل للبوابة أصلًا. الخيار ده بيخلي `hotspotd`
يراقب جدول الـMAC بتاع البريج (`bridge monitor fdb`): الجهاز اللي بيخرج فعلاً
(مش تنقّل بين ترددين — بنستنى ثانيتين ونتأكد) بنقفله في openNDS، وجلسة الكارت
بتفضل مفتوحة بالرصيد (`reconnectKeepSec` = نص ساعة)، فلما يرجع بيعدّي على
صفحة المتبقي ويدخل لوحده من غير ما يكتب الكود تاني.

- الجهاز اللي مش بيفتح متصفح (تلفزيون/كاميرا): بعد 25 ثانية بنأكده إحنا
  بـ`ndsctl auth` بالباقي، عشان مايفضلش من غير إنترنت.
- التشغيل: `RECONNECT="on"` في `/etc/hotspotd/hotspotd.conf` + `/etc/init.d/hotspotd restart`.
- الإيقاف: `RECONNECT="off"` + نفس الـrestart. **الـrestart ده للبرنامج بتاعنا
  بس — مابيقطعش أي متصل** (openNDS وجلساته مابتتلمسش).
- محتاج أمر `bridge` (موجود في OpenWrt عادةً). لو مش موجود، الميزة بتقف وبتكتب
  في اللوج `opkg install bridge` — مفيش أي أثر تاني.

## 10. التسطيب بملف واحد

- `install.sh` لوحده كفاية: بينزّل `hotspotd-linux-<arch>` و`binauth.sh` و`hotspotd.init`
  من نفس الـ release (`releases/latest/download`) ويتحقق من `SHA256SUMS` قبل التسطيب.
- لو `openwrt/binauth.sh` و`openwrt/hotspotd.init` موجودين جنبه (زي ما في Source code zip)
  بيستخدمهم من غير تحميل.
- **لو `binauth.sh` مش موجود ومش عارف ينزّله، التسطيب بيقف** برسالة واضحة. قبل كده كان
  بيكمل بتحذير، والنتيجة إن الجهاز بيدخل من غير حدود من أول لحظة — يعني الحدود كلها
  اللي في الملف ده مش شغالة.
- `hotspotd.init` لو مش موجود ولا نزل، بيتكتب من الأول جوه السكربت (نفس المحتوى).

## 11. مكان سكربت BinAuth حسب نسخة openNDS (مهم على 25.12)

**OpenWrt 25.12 بييجي مع openNDS 10.3.1 من الـ routing feed، مش 11.x.** والنسختين
بياخدوا سكربتنا من مكانين مختلفين:

| النسخة | إزاي بتلاقي السكربت | السطر |
|---|---|---|
| 10.3.1 | مسار ثابت جوه `binauth_log.sh` نفسه: `custombinauthpath="/usr/lib/opennds/custombinauth.sh"` وبعدين `. $custombinauthpath` | `forward_authentication_service/binauth/binauth_log.sh:294-297` |
| 11.x | `custombinauthpath=$(ndscfg get_option_from_config custombinauth)` — يعني خيار uci، ولو فاضي بيرجع لنفس المسار الثابت | `binauth_log.sh:296-299` |

10.3.1 **مفيهاش خيار `custombinauth` أصلاً**، فلو حطينا السكربت في `/etc/hotspotd/binauth.sh`
بس وظبطناه في uci، النسخة دي مش هتلاقيه وهتشتغل بالافتراضي — يعني مفيش سرعة ولا داتا
من أول لحظة.

**والإزالة:** `uninstall.sh` بيشيل النسختين — `/etc/hotspotd/binauth.sh` و`/usr/lib/opennds/custombinauth.sh` — لأن 10.x بيفضل يحمّل التانية لو سيبتها.

**اللي بيعمله install.sh دلوقتي:** بيحط الأصل في `/etc/hotspotd/binauth.sh`، ونسخة على
`/usr/lib/opennds/custombinauth.sh` (المسار اللي 10.x بيقراه)، **وكمان** بيظبط
`custombinauth` في uci لـ 11.x. بيعرف النسخة من `apk info opennds` أو
`opkg list-installed opennds`، ولو مش عارف بيرجع لقراءة `custombinauthpath` من
`binauth_log.sh` نفسه. وبيطبع في اللوج (وسطر في `logread`) إيه الميكانيزم اللي اشتغل.

**السكربت نفسه بيغطي النسختين:** بيعرّف `sessiontimeout` (11.x) و`session_length`
(10.x) بنفس القيمة، وباقي الأسماء (`upload_rate`/`download_rate`/`upload_quota`/
`download_quota`) واحدة في النسختين. والـ custom بيوصل في `$7` في نداء `auth_client`
في النسختين.

### أوامر التحقق

```sh
apk info opennds | head -2                 # أو: opkg list-installed opennds
ls -l /usr/lib/opennds/custombinauth.sh    # لازم موجود وقابل للتنفيذ (10.x بيقراه)
ls -l /etc/hotspotd/binauth.sh             # الأصل
uci get opennds.@opennds[0].custombinauth  # لـ 11.x
logread | grep hotspotd-install            # سطر فيه mech=... ونسخة openNDS
logread | grep hotspotd-binauth            # بعد أول دخول بكارت
```

### حاجتين لازم تتعرف

1. **مصيدة الـ 60× (القسم 7ج) مش موجودة في 10.3.1** — `auth.c` هناك بيحط
   `client->session_end = now + seconds` على طول (سطر 234) من غير مقارنة بـ
   `60 × sessiontimeout`. يعني الخطر ده خاص بـ 11.x.
   **بس `sessiontimeout='0'` لسه صح على 10.3.1**، لسبب تاني: كارت من غير حد وقت
   (SessionMin = 0، كارت داتا بس) بيسيب `seconds = 0`، وopenNDS ساعتها بيرجع للقيمة
   العامة ويقطع الجلسة عند 1440 دقيقة. بالصفر مفيش قطع من عنده، والـ poll بتاعنا هو
   اللي بيقرر.
2. **`auto_run` مش موجود في 10.3.1** — `conf.c` هناك مفيهوش السطر ده. وجوده في
   `/etc/config/opennds` مش بيضر (خيار زيادة محدش بيقراه)، فسايبينه عشان 11.x.

## 12. dnsmasq-full والـ walledgarden (أهم بند في المنع)

**المشكلة اللي اتشافت على 25.12.6:** openNDS بيحط قائمة الـ walledgarden في dnsmasq
عن طريق `nftset`. dnsmasq العادي في OpenWrt **مش مبني بدعم nftset**، فالسطر بيفشل:

```
Warning: dnsmasq nftset complile option not available - Upgrade to dnsmasq-full version. Trying ipset option....
Warning: dnsmasq ipset complile option not available -- Upgrade to dnsmasq-full version. Unable to configure walledgarden....
Dnsmasq reload failed!
```

(`libopennds.sh:1583` و`:1595`، و`src/main.c:987` للسطر الأخير.) النتيجة على الأرض:
العملاء بيفضلوا Preauthenticated **وبياخدوا إنترنت كامل** — يعني الكروت كلها بلا معنى.

### اللي بيعمله install.sh

1. **القسم 2ب:** لو `dnsmasq-full` مش مسطّب أو `dnsmasq --version` مفيهوش `nftset`،
   بيعمل `apk update` (أو `opkg update`) وبعدها `apk del dnsmasq` + `apk add dnsmasq-full`
   (وبديل `opkg` للنسخ القديمة)، ويعيد تشغيل dnsmasq، **ويفحص تاني** إن `nftset` بقى
   موجود. لو لسه ناقص، التسطيب بيقف — مش بيكمل بتحذير.
2. **القسم 7:** بعد تشغيل openNDS، بيدور في `logread` على `Unable to configure walledgarden`
   أو `Dnsmasq reload failed`، وبيقف لو لقاهم.
3. **القسم 7 (الفحص الحقيقي):** اللوج مش دليل. السكربت بيبص على القواعد نفسها في nft:
   - **عائلة الجدول بتختلف حسب النسخة:** 11.x بتعمل `inet nds_filter`، و10.x (اللي جوه
     OpenWrt 25.12) بتعمل `ip nds_filter` — والسكربت بيكتشف العائلة بنفسه.
     أسماء السلاسل واحدة في النسختين: `ndsNET` (للإنترنت) و`ndsRTR` (للراوتر).
   - **`ndsNET` لازم يكون آخرها رفض** — `add rule ... ndsNET counter reject`
     (`src/fw_iptables.c:517` في 11.2.0 و`:416` في 10.3.1).
   - **`ndsRTR` لازم يكون فيها بورت صفحة الدخول** (`$FAS_PORT`) — التفصيل في 13.
   - **set الـ walledgarden:** `nft list set <family> nds_filter walledgarden`
     (`libopennds.sh:1634` بيعمله `nft add set`)، وقاعدة
     `ip daddr @walledgarden ... accept` في `ndsNET` (`libopennds.sh:1685`).
     الاتنين دول تحذير مش وقف: من غيرهم المواقع المسموحة قبل الدخول مش هتشتغل،
     لكن صفحة الدخول نفسها على الراوتر شغالة.
   - لو مفيش جدول `nds_filter` لا بـ `inet` ولا بـ `ip` → openNDS مش شغال، والسكربت
     بيطبع تحذير (مش بيوقف، لأن ممكن يكون لسه بيقوم).
   - السكربت بيستنى لحد 20 ثانية إن الـ set يتعمل، لأن openNDS بيعمله بعد ما يقوم.
   - **مفيش `iptables` ومفيش `ss` على 25.12** — كل الفحص بـ `nft`، ومفيش أي اعتماد عليهم.

   **من غير آخر قاعدة رفض في `ndsNET`، العميل اللي مش مسجل بيعدّي.** ده الفحص اللي
   بيمنع المشكلة اللي شوفناها من إنها تتكرر من غير ما حد ياخد باله.

### أوامر التحقق على الراوتر

```sh
dnsmasq --version | grep -o nftset            # لازم يطبع nftset
apk info -e dnsmasq-full && echo ok           # أو: opkg list-installed | grep dnsmasq-full
nft list tables | grep nds_filter             # ip nds_filter على 10.x، inet nds_filter على 11.x
nft list set ip nds_filter walledgarden       # الـ set بتاع البوابة (أو inet حسب النسخة)
nft list chain ip nds_filter ndsNET           # لازم: @walledgarden accept، وآخر سطر reject
logread | grep -iE "walledgarden|Dnsmasq reload"   # مفيش ولا سطر فشل
```

### حاجات لازم تتعرف

- استبدال dnsmasq بـ dnsmasq-full بيعيد تشغيل dnsmasq، فالأجهزة اللي على الشبكة
  بتجدد DHCP بعدها — ده طبيعي ومش عطل.
- `dnsmasq-full` بياخد مكان `dnsmasq` (بينفعّش الاتنين مع بعض)، وإعدادات
  `/etc/config/dhcp` بتفضل زي ما هي.
- الفحص بيشتغل على القواعد الحية: قواعد `preauthenticated_users` بتتزاد في أول
  السلسلة (`index 2`)، والرفض بيفضل آخرها. يعني الفحص بيثبت إن البوابة بتقفل
  العميل اللي مش مسجل، وإن البوابة نفسها مفتوحة له قبل الدخول.

## 13. بورت صفحة الدخول (2080) لازم يكون مسموح من العميل للراوتر

**العَرَض:** الموبايل بياخد تحويل البوابة صح، وبعدين بيقول
`http://192.168.50.1:2080/fas?... net::ERR_CONNECTION_REFUSED`.

**السبب:** openNDS بيقفل كل حاجة على الراوتر ما عدا خدمات التشغيل، وآخر سلسلة
`ndsRTR` رفض. سطر السماح لبورت الـ FAS openNDS بيضيفه بنفسه، **بس بشرط**:

```c
if (fas_port != 0 && fas_port != gw_port && strcmp(fas_remoteip, gw_ip) == 0 && strcmp(fas_remotefqdn, gw_fqdn) == 0)
```

(`src/fw_iptables.c:463`). إحنا حاطين `gatewayfqdn='disable'`، و`fasremotefqdn`
الافتراضي `disabled` — القيمتين مختلفتين، فالشرط مش بيتحقق ومفيش سطر بيسمح بـ 2080.

**ممنوع الحل الغلط:** `fasremotefqdn='disable'` بيعدّي شرط المقارنة، بس `fw_iptables.c:401`
بيشوف إن القيمة مش `disabled` فيحاول يعمل `resolve_fqdn "disable"` — يعني openNDS
بيحاول يحل دومين اسمه disable وبيعطل.

**الحل الصح:** السماح من ناحيتنا — `users_to_router` فيها `allow tcp port 8080`
و`allow tcp port 2080` (`install.sh` القسم 5ب، البورتين في متغيرين `API_PORT` و`FAS_PORT`).

**أوامر التحقق:**

```sh
uci get opennds.@opennds[0].users_to_router          # لازم 8080 و2080
nft list chain ip nds_filter ndsRTR | grep 2080      # لازم: tcp dport 2080 counter accept
netstat -ltnp | grep 2080                            # لازم hotspotd سامع على :::2080 (مفيش ss على 25.12)
```

الفحص ده بقى جزء من القسم 7 في `install.sh`: لو `ndsRTR` مفيهاش البورت، التسطيب بيقف
ويقول السبب، لأن من غيرها محدش يقدر يدخل أصلاً.

## 14. أمان تغيير الحزم والتوقّف عند فشل البوابة (v1.0.11)

### 14-1. dnsmasq-full: الاستبدال الأول، والإزالة خطة تانية، والرجوع مضمون

الترتيب في القسم 2ب:

1. `apk add dnsmasq-full` من غير إزالة (لو apk عرف يستبدل، ده أنضف).
2. لو فشل: `apk del dnsmasq` وبعدها `apk add dnsmasq-full`.
3. لو فشل كمان: `apk add dnsmasq` — **يرجّع dnsmasq العادي** عشان الشبكة ما تفضلش من غير
   DHCP/DNS، ويكمل بتحذير. (نفس الترتيب بـ `opkg`.)

قبل كده كان بيعمل `apk del dnsmasq` الأول وبعدها `die` لو التسطيب فشل — يعني راوتر
من غير DHCP/DNS وكل الأجهزة بتقع. الفحص اللي بيوقف التسطيب بقى في القسم 7 (بعد ما
الخدمة تشتغل) لأنه هو اللي بيقيس النتيجة الفعلية.

### 14-2. التوقّف عند فشل قواعد البوابة

لو الفحص في القسم 7 فشل (مفيش رفض في آخر `ndsNET`، أو بورت صفحة الدخول مش مسموح)،
السكربت بيوقف `opennds` و`hotspotd` قبل ما يخرج، ويطبع إن الشبكة بقت راوتر عادي
(مفيش بوابة ومفيش حدود) — عشان مايفضلش نص بوابة شغال والمستخدم فاكرها شغالة.

### 14-3. أساسيات `users_to_router` (53/67/22/443) بتتضاف من openNDS نفسه

`users_to_router` في uci **بيستبدل** القائمة الافتراضية، لكن openNDS بيضيف الأساسيات
جوا `create_client_ruleset` قبل قواعدنا: `udp 53`, `udp 67`, `tcp 22`, `tcp 443`
(`libopennds.sh:1777-1790` في 10.3.1 و`:1968-1982` في 11.2.0). يعني حط 8080 و2080
بس مش بيقفل SSH ولا DNS ولا DHCP ولا 443.

الفحص في القسم 7 بيتأكد إن الأربعة دول فعلًا ظاهرين في `ndsRTR`، وبيطبع تحذير لو
واحد منهم ناقص — لأن السلسلة آخرها رفض، فغيابهم معناه إن إدارة الراوتر بتتقفل.

أمر التحقق على الراوتر:

```sh
nft list chain ip nds_filter ndsRTR | grep -E "dport (22|53|67|443|8080|2080) "
```

لازم تشوف الستة، وآخر السلسلة `counter reject`.

## 14ب. مراجعة الشريك على v1.0.11 (v1.0.12)

1. **dnsmasq-full**: `dnsmasq-full` و`dnsmasq` بيتعارضوا في نفس الملفات، فالإضافة الأول بتفشل تقريبًا دايمًا. الترتيب بقى: `apk fetch`/`opkg download` للباكدج الأول، بعدين إزالة `dnsmasq`، بعدين إضافة `dnsmasq-full` (ومن الملف المحلي لو الريبو فشل). ولو الرجوع لـ`dnsmasq` فشل كمان، السكربت بيموت برسالة واضحة بدل ما يقول "رجّعت dnsmasq" وهو مش موجود: `[ -x /usr/sbin/dnsmasq ]` (فحص الملف مش `command -v`، لأن الـhash cache بتاع الـshell بيكدب).
2. **فشل walledgarden** بقى بيمر على `fail_gateway` مش `die` عادي، و`fail_gateway` بقى بيعمل `disable` للخدمتين كمان مش `stop` بس — عشان البوابة الناقصة ما ترجعش بعد reboot.
3. **فحص البورتات 22/53/67/443**: بقى يشترط وجود قاعدة `accept` فعلية لنفس البورت. `grep "dport 22"` لوحده كان بيعدّي حتى لو القاعدة `drop`. و11.x بتحط `tcp 53` كمان، فالقبول على 53 بأي بروتوكول.
4. أرقام السطور في التعليقات اتشالت (بتتغير بين نسخ openNDS) وبقى مكتوب اسم الدالة `create_client_ruleset` بس.

## 15. مراجعة الشريك على v1.0.14 (v1.0.16)

### 15-1. الطرفية: التايم أوت بقى بيقتل الأمر فعلًا

`sleep 30` مع `timeout_sec=2` كان بيرجع بعد 30 ثانية (وأحيانًا يعلّق أكتر)، لأن
`exec.CommandContext` بيقتل الـ`sh` بس، والأمر اللي جواه بيفضل ماسك الأنبوب، و`Run()`
بيستنى لحد ما الأنبوب يقفل. الإصلاح: `Setpgid` + قتل مجموعة العمليات كلها عند انتهاء
الوقت (`syscall.Kill(-pid, SIGKILL)`)، و`WaitDelay = 2s` كشبكة أمان. الاختبار
`TestExecTimeoutKillsCommand` بيقيس الزمن الحقيقي (رجّع في 2.0 ثانية بدل 30).

### 15-2. الحاجز بقى واحد لكل المسارات

كان في نسختين من الحاجز: واحدة في `api.go` فيها عدّاد المحاولات (429 بعد 10 محاولات)،
وواحدة في `files.go` من غير عدّاد — فـIP محظور كان لسه بياخد 401 على `/api/exec`
و`/api/files*` و`/api/portal*` ويجرّب بلا حدود. دلوقتي `authGuard` واحدة بيستخدمها
الاتنين، وفي اختبار `TestExecRateLimited` بيتأكد إن 429 بيوصل على `/api/exec` و`/api/files`.

### 15-3. الرجوع الآمن: `sh install.sh --restore-config`

- بيتأكد إن الملف سليم الأول: `tar tzf` قبل أي فك، والفك في مجلد مؤقت ثم النقل —
  فملف تالف مايسيبش `/etc/config` نص-مكتوب (يعني راوتر من غير شبكة).
- بيوقف `opennds` و`hotspotd` قبل الفك (hotspotd بيكتب في `/etc/config/opennds`).
- أول نسخة نضيفة بتتحفظ باسم ثابت `$BK_DIR/etc-config-clean.tar.gz` ومابيتكتبش عليها
  تاني، فلو السكربت اتشغّل كذا مرة النسخة الأصلية تفضل موجودة.
- بيتكتب ملف مستقل `$BK_DIR/restore.sh` ونسخة من `install.sh` في نفس المجلد، فالرجوع
  شغال بعد reboot حتى لو السكربت الأصلي كان في `/tmp` أو بيتقرا من stdin.
- الاختبار `TestInstallShRestoreConfigSafe` بيشغّل السكربت على مسارات مبدّلة في مجلد
  مؤقت: tar تالف مايغيّرش الملف، والنسخة السليمة بترجّعه.

### 15-4. تقرير المبيعات بتوقيت القاهرة

الراوتر ساعته UTC، فكان يوم البيع بيتحسب غلط ويتزحزح ساعتين. دلوقتي التقرير بيحسب
اليوم بـ`Africa/Cairo` (قاعدة المناطق مدمجة في البرنامج عن طريق `time/tzdata`، فمش
محتاج tzdata على الراوتر)، ولو القاعدة مش موجودة بيرجع لـ+02:00.

### 15-5. تحذير الطرفية: أوسع، ومكتوب إنه تنبيه مش حماية

الفحص القديم كان بيفوّت `sh -c reboot` و`$(reboot)` و`cp /tmp/x /etc/config/network`.
بقى أي أمر فيه `/etc` أو `/sbin` أو فعل خطير (rm/mv/cp/dd/tee/ln/uci/sed -i/nft/...)
بينبّه، مع استثناء أوامر القراءة البسيطة (`cat /etc/config/opennds`, `logread`) عشان
ماتبقاش مزعجة. النص بقى "تحذير: الأمر ده ممكن يغيّر الراوتر" و"ده تنبيه مش حماية" —
لأن أي حد عنده كلمة السر يقدر يكتب أي أمر.

## 16. مراجعة v1.0.16 (v1.0.17)

### 16-1. اقفل لوحة الإدارة على جهازك قبل أي عملاء حقيقيين

اللوحة (بورت 8080) بـHTTP عادي، وعملاء الهوت سبوت على نفس الشبكة. حد منهم يقدر
يلقط الـtoken (ARP spoofing أو sniffing)، والـtoken بيدّي طرفية root. الحل:

```sh
sh install.sh --admin-mac AA:BB:CC:DD:EE:FF   # الـMAC بتاع جهازك اللي بتشغّل منه التطبيق
sh install.sh --admin-mac off                 # لو غلطت أو عايز ترجع زي الأول
```

**تحذير: `--admin-mac` في v1.0.17 كان بايظ.** كان بيستخدم `trustedmac` (بيدّي إنترنت ببلاش
للـMAC ده من غير كارت) وبيشيل 8080 من `users_to_router`، وقواعد openNDS (ndsRTR) بتتنفّذ قبل
fw4 وبتنتهي بـreject، فاللوحة كانت بتتقفل على الكل حتى أنت. اتشال بالكامل في v1.0.18.
لو شغّلته على v1.0.17: شغّل `install.sh` الجديد أو `--admin-mac off`، وهو بينضّف القديم.

اللي بيحصل دلوقتي (v1.0.18): الأمر بيكتب `ADMIN_MAC` في `/etc/hotspotd/hotspotd.conf` وبيعمل
restart لـhotspotd بس. hotspotd بيقرا MAC صاحب كل طلب من جدول الجيران، ولو مش هو الأدمن
بيرد 403 حتى لو التوكن صح (و127.0.0.1 دايمًا مسموح). أي فشل في قراءة الجدول = رفض.
مفيش لمس لـopenNDS ولا الفايروول، و8080 فاضل مفتوح للشبكة زي v1.0.16، والـSSH مابيتأثرش.
`--admin-mac off` بيشيل القفل. الافتراضي من غير قفل.

تحسينات v1.0.19 على القفل:
- التوكن بيتفحص الأول (401) وبعدين الـMAC (403)، فعميل من غير توكن مايقدرش يخلّي الراوتر يشغّل `ip neigh` كتير.
- (v1.0.20) الكاش بقى للرفض بس و3 ثواني: كل قبول بيتأكد من جدول الجيران في لحظته. التفاصيل في 17-1.
- لو كتبت `ADMIN_MAC` غلط بإيدك في hotspotd.conf، الخدمة والبوابة بيشتغلوا عادي من غير قفل واللوج بيحذّر (مابتقفش).
- تنضيف trustedmac بقى من غير شرط وجود admin_mac القديم: أي trustedmac في openNDS بيتشال (النظام ده ماستخدمهوش غير في v1.0.17)، و`uninstall.sh` بيشيله كمان. لو كنت حاطط trustedmac بإيدك لسبب تاني، ضيفه تاني بعد التسطيب.

تنبيهات القفل:
- موبايلات بـMAC عشوائي/خاص لكل شبكة (iPhone/Android) هتظهر للراوتر بـMAC غير اللي شايفه في إعدادات الجهاز، فممكن تتقفل بره. استخدم الـMAC اللي الراوتر شايفه (`ip neigh | grep IP_بتاعك`) أو اقفل الـ private MAC للشبكة دي. ويندوز: نفس الموضوع لو "Random hardware addresses" شغال.
- لو أمر `ip` مش موجود على الراوتر، القفل بيرفض الكل (مش بيفتح)، ومن SSH `sh install.sh --admin-mac off` يرجّعك.
- لو اتقفلت: SSH ثم `sh install.sh --admin-mac off`.

مهم تعرف حدوده: ده طبقة زيادة مش حدّ أمني كامل. الـMAC ممكن يتزوّر، والـHTTP ممكن
يتلقط على نفس الشبكة. الأقوى إن جهاز الإدارة يكون على AP/LAN منفصل عن العملاء، أو
تستخدم نفق SSH (`ssh -L 8080:127.0.0.1:8080`) كخيار اختياري. اتجرّب بتستات Go وflow
بجدول جيران وهمي، مش على راوتر حقيقي.

شوف الـMAC بتاع جهازك على Windows: `ipconfig /all` (Physical Address) وبدّل `-` بـ`:`.
لازم تكون على نفس شبكة الراوتر (مش عن طريق VPN ولا جهاز تاني بيعمل NAT).

### 16-2. `--restore-config`: بيشيل ملفات اتضافت بعد النسخة

لو `/etc/config/opennds` أو `hotspotd` مش موجودين في النسخة، بيتمسحوا بعد الرجوع،
وبيتعمل `disable` للخدمتين (مش stop بس) عشان openNDS مايشتغلش بعد reboot من غير
hotspotd. نفس الكلام في `restore.sh` المستقل.

### 16-3. تجديد الكارت بيسجّل الأثر

كل تجديد بيتكتب في اللوج (الكارت + IP اللي طلب + الاستهلاك قبل التصفير) وبيتحفظ في
`renewals` على الكارت (آخر 10: الوقت والثواني والبايتات قبل التصفير). الاستهلاك
القديم مابيضيعش.

## 17. مراجعة v1.0.19 (v1.0.20)

### 17-1. كاش قفل الإدارة: الرفض بس، 3 ثواني

- في v1.0.19 كان بيتكاش القبول والرفض مع بعض 8 ثواني. المشكلة: لو جهازك (الأدمن) خرج
  من الشبكة وDHCP إدا نفس الـIP لجهاز تاني، الجهاز التاني كان بياخد 200 لو معاه التوكن
  الصح، لحد ما الـ8 ثواني تخلص.
- من v1.0.20: القبول مش بيتكاش خالص، كل طلب من جهاز الإدارة بيتأكد من `ip neigh` في
  لحظته. الرفض بس بيتكاش 3 ثواني (بحد أقصى 256 IP)، فالفلود لسه محمي: عميل معاه توكن
  وMAC غلط بياخد 403 من الكاش من غير `ip neigh` في كل طلب.
- يعني بعد ما تصلّح الـMAC أو تنقل الجهاز، أقصى استنى 3 ثواني.
- التستات: `TestAdminAcceptNotCached` و`TestAdminDenyCacheExpires`.

### 17-2. `uninstall.sh` بيقول trustedmac اللي شاله

- قبل كده `uci delete trustedmac` كان بيمسح أي قيمة، حتى لو إنت اللي حاططها بإيدك قبل
  التسطيب، ومن غير ما تقول.
- دلوقتي بيطبع القيمة اللي لقاها + الأمر اللي يرجّعها. لو مفيش قيمة، مفيش كلام.
- التست: `TestUninstallWarnsAboutTrustedmacValue`.

### 17-3. QR على الكروت

> من v1.0.51 الكروت بتتطبع من غير QR. الكلام ده للكروت المطبوعة قبل كده.

- الكارت فيه QR (15 مم، ECC متوسط) جنب الكود، بيشاور على `http://<عنوان الراوتر>:2080/c/<الكود>`.
- العميل بيمسحه بكاميرا التليفون وهو متوصل بالواي فاي وقبل ما يسجل: البوابة بتفتح والكود
  بيتبعت لوحده. لو داتا الموبايل مفتوحة التليفون ممكن يفتح الرابط عليها ومايوصلش: يقفلها.
- الكروت المطبوعة قبل v1.0.48 الـQR فيها على بورت 80، وopenNDS بيرد عليه 404: الكود فيها
  شغال بالإيد، بس الـQR محتاج طباعة جديدة.
- بعد الدخول مابيرجعش لـ`/c/CODE` (ده مش صفحة موجودة على الراوتر)، بيروح لصفحة الفحص
  العادية `generate_204`.
- العنوان اللي بيتطبع هو عنوان الراوتر اللي في إعدادات التطبيق وقت الطباعة. لو غيّرت
  IP الراوتر، اطبع الدفعة تاني (الكروت القديمة الكود فيها لسه شغال، بس الـQR هيفتح عنوان
  مش موجود).
- المفتاح «QR على الكارت» في تاب الكروت، شغال افتراضيًا. لو قفلته، الكارت زي v1.0.19
  بالظبط. ولو عنوان الجهاز مش مكتوب في الإعدادات، المفتاح بيتقفل لوحده.
- التصميم المخصص للبوابة: الكود بيتملا بسكربت صغير بيدوّر على `input[name=code]`، فمش
  لازم تعدّل HTML بتاعك.
- اللي اتأكدت منه هنا: الورقة اترندرت صورة 300 DPI و40/40 QR اتقروا صح وطلعوا نفس
  الروابط، والقراءة نجحت كمان مع blur ونص الدقة. اللي لسه محتاج جهاز: مسح فعلي بكاميرا
  موبايل على ورق مطبوع (أحمد هو اللي هيجرّبه).

### 17-4. مراجعة v1.0.20 (بند P3، هينزل مع الإصدار الجاي)

- **الكود في history المتصفح:** الـblob اللي في شريط العنوان فيه `originurl`، ولو الدخول
  جاي من QR يبقى فيه الكود، والـbase64 سهل يتفك. ده مش من الـQR بس — أي دخول بيمرّ
  على نفس الشكل. الكود مطبوع على الكارت أصلًا فالخطر ضعيف. من الإصدار الجاي:
  مفيش كاش للصفحات (`Cache-Control: no-store`).
- **مسح العنوان: اترجعنا عنه.** جرّبنا `history.replaceState` بعد تعبئة الكود، بس بعد
  المسح أي refresh قبل الدخول بيرجّع صفحة «افتح الصفحة من الشبكة» (الـblob مابقاش في
  العنوان) — عميل يقفل الشاشة ويرجع يلاقي صفحة ميتة، وده أسوأ من الكود في الـhistory.
- **8080 من غير HTTPS:** التطبيق بيكلم الراوتر بـ`http://` على الشبكة المحلية، والتوكن
  ماشي نص مكشوف في نفس الشبكة. أي حد على نفس الـL2 يقدر يلقطه لو عنده وصول للترافيك
  (المفتاح WPA2/3 بيحمي من بره، مش من جوّه). اللي بيحمي فعليًا: قفل `--admin-mac`،
  أو نفق SSH (`ssh -L 8080:127.0.0.1:8080`).
- **حد لصفحة الدخول:** كل GET على `/fas` بيعمل تذكرة، وخريطة التذاكر سقفها 5000، ففلود
  كان ممكن يطرد تذاكر عملاء تانيين. بقى فيه حد 30 طلب في الدقيقة لكل IP (429 بعده)،
  والراوتر نفسه (127.0.0.1) مش متحدود. التستات: `TestFASRateLimitPerIP`،
  `TestFASNoStoreHeaders`، `TestQRPrefillKeepsURL`.
- **أجهزة ورا راوتر/ريبيرتر:** الحد لكل IP، فكل الأجهزة اللي ورا راوتر تاني (NAT)
  بتظهر للراوتر بنفس الـIP وبتشترك في نفس الـ30 في الدقيقة. مع العملاء المباشرين
  (كل موبايل IP لوحده) ده مش بيأثر.
- **صفحات الرسائل (429 / من غير blob / جهاز مش مطابق):** كان فيها باج من v1.0.19:
  اسم الشبكة كان بيطلع `%!s(MISSING)` في العنوان، لأن `fasHead` كان format string فيه
  `%s` مرتين. اتصلح في التلاتة (`fasPage` بتحل محل `Fprintf`)، وبقى فيهم زرار
  «جرّب تاني» وrefresh تلقائي 30 ثانية في صفحة الـ429 (iOS مالوش زرار reload).
  التستات: `TestFASPlainPagesHaveNetworkName`، `TestFAS429Page`.
- **تحديث الصفحة:** الـblob فاضل في العنوان زي الأول، فـrefresh قبل الدخول بيرجع نفس
  الصفحة والكود لسه متكتب. مسح العنوان اتشال خصيصًا عشان ده.

### 18-3. تسطيب من غير إنترنت على الراوتر

الراوتر ممكن يبقى مش واصل لـ GitHub (شبكة مقفولة). في الحالة دي:

1. نزّل `hotspotd-linux-<arch>` من صفحة Releases على جهازك.
2. انقله: `scp hotspotd-linux-amd64 root@192.168.1.1:/tmp/`
3. على الراوتر: `sh install.sh /tmp/hotspotd-linux-amd64`

`install.sh` بيستخدم الملف اللي معاك بدل ما ينزّله، وبيستخدم نسخة `binauth.sh`
المسطبة على الراوتر لو مش قادر ينزّلها. لو `install.sh` نفسه مش موجود على
الراوتر، انقله هو كمان بنفس الطريقة.

البرنامج مش محتاج أمر `install` (مش موجود في busybox) — التسطيب بـ `cp` و`chmod`.

