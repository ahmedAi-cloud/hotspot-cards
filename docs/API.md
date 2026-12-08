# API

كل الطلبات بتحتاج هيدر `X-Token: <كلمة السر>`. الردود JSON.

| الطريقة | المسار | إيه بيعمل |
|---|---|---|
| GET | `/health` | فحص بسيط بدون توكن |
| GET | `/api/ping` | نسخة البرنامج + حالة openNDS + إحصائيات |
| GET | `/api/stats` | عدد الكروت حسب الحالة |
| GET | `/api/profiles` | البروفايلات + عدد كروت كل واحد |
| POST | `/api/profiles` | إضافة/تعديل بروفايل |
| PUT | `/api/profiles/{id}` | تعديل بروفايل |
| DELETE | `/api/profiles/{id}` | حذف بروفايل |
| GET | `/api/cards?q=&status=&profile=&limit=&offset=&batch=&code=` | قائمة الكروت. `batch` بفلتر دفعة، و`code` بيرجع كارت واحد بالكود بالظبط |
| POST | `/api/cards/batch` | توليد دفعة `{profile_id,count,batch,note}` |
| POST | `/api/cards/import` | استيراد `{profile_id,codes:[],note}` |
| GET | `/api/cards/batch/{batch}` | كل كروت دفعة (لإعادة الطبع من غير ما الأكواد تفضل في الذاكرة) |
| GET | `/api/batches` | الدفعات اللي اتولدت: الاسم، عدد الكروت، الجديد، البروفايل، وتاريخ التوليد (الأحدث الأول) |
| GET | `/api/cards.csv?q=&status=&profile=&batch=&code=` | تصدير الكروت CSV بنفس فلاتر `/api/cards` — UTF-8 مع BOM، بيفتح في Excel |
| GET | `/api/cards/{code}` | كارت واحد + جلساته (`card` كائن واحد مش مصفوفة) |
| POST | `/api/cards/{code}/disable` | تعطيل |
| POST | `/api/cards/{code}/enable` | تفعيل |
| DELETE | `/api/cards/{code}` | حذف |
| GET | `/api/active` | المتصلين دلوقتي — كل صف فيه بيانات الكارت كمان: `card_used_bytes`, `card_remain_bytes`, `card_remain_sec`, `card_expires_at` |
| POST | `/api/active/{mac}/kick` | قطع عميل |
| GET | `/api/settings` | إعدادات صفحة الدخول |
| PUT | `/api/settings` | حفظ `{net_name,phone,note,card_template}` — `card_template` 1/2/3 |
| GET | `/api/backup` | نسخة كاملة من الكروت والبروفايلات |
| POST | `/api/restore` | استرجاع نسخة `{profiles:[],cards:[]}` — بيضيف الناقص بس |
| GET | `/api/report/sales?from=&to=&format=csv` | تقرير المبيعات: كروت اتباعت، الإيراد، الاستهلاك لكل يوم + الإجمالي. `format=csv` بيرجع ملف CSV بترميز UTF-8 مع BOM |
| GET | `/api/system` | صحة الراوتر: التشغيل، الحمل، الحرارة، الذاكرة، التخزين، وحالة الخدمات |
| POST | `/api/cards/disable-expired` | تعطيل كل كارت عدّت صلاحيته |
| GET | `/api/files?path=` | قائمة ملفات/مجلدات على الراوتر |
| GET | `/api/files/download?path=` | تنزيل ملف |
| POST | `/api/files/upload?path=` | رفع ملف (multipart باسم `file`) |
| POST | `/api/files/mkdir` | `{path}` |
| POST | `/api/files/rename` | `{from,to}` |
| POST | `/api/files/delete` | `{path}` — المجلد لازم يكون فاضي، وممنوع الكتابة في `/proc` و`/sys` و`/dev` |
| POST | `/api/exec` | تنفيذ أمر `{cmd,timeout_sec}` — بيرجع `{code,output,truncated}` |
| GET | `/api/portal` | تصميم البوابة الحالي + الافتراضي + أسماء المتغيرات |
| PUT | `/api/portal` | حفظ `{login,status,prices}` — صفحة الدخول لازم يكون فيها `action="/login"` و`name="code"` |
| POST | `/api/portal/reset` | رجوع للتصميم الافتراضي |

## صفحات البوابة

- `GET /fas` و `GET /` — صفحة الكود (التصميم الغامق الأحمر).
- `GET /status` — استهلاك الجهاز: المتبقي من الباقة والوقت، النسبة، الأيام المتبقية. بيقرا الجلسة من MAC الجهاز، وكمان بيقبل `?code=` لكارت مش متصل.
- `GET /prices` — جدول الباقات والأسعار.

## تصميم البوابة من التطبيق

صفحة الدخول والحالة والأسعار كل واحدة HTML كامل بيتحفظ في قاعدة البيانات، وأي `{{متغير}}` بيتبدل وقت العرض (`{{net}}`, `{{error}}`, `{{usage}}`, `{{rows}}`, `{{code}}`, `{{profile}}`, `{{phone}}` ...). لو صفحة الدخول المخصصة ناقصها حقل `code` أو فورم `/login`، الحفظ بيترفض عشان الدخول ما يقفش، وأي تصميم بايظ بيرجع للافتراضي وقت العرض.

## صفحة الدخول (openNDS FAS)

- `GET /fas` و `GET /` — صفحة الكود.
- `POST /login` — فورم `fas` + `t` + `code`. الـ `t` تذكرة بتطلع في صفحة `GET /fas` وبتنتهي بعد 5 دقايق، والطلب لازم ييجي من نفس IP العميل اللي في البلوب، وإلا بيرجع 403.

## أمثلة

```sh
curl -s -H "X-Token: SECRET" http://192.168.1.1:8080/api/stats
curl -s -H "X-Token: SECRET" -X POST http://192.168.1.1:8080/api/cards/batch \
  -d '{"profile_id":"p_xxx","count":40,"batch":"4 ديسمبر","note":""}'
```
