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
| GET | `/api/cards?q=&status=&profile=&limit=&offset=` | قائمة الكروت |
| POST | `/api/cards/batch` | توليد دفعة `{profile_id,count,batch,note,code_len}` |
| POST | `/api/cards/import` | استيراد `{profile_id,codes:[],note}` |
| GET | `/api/cards/{code}` | كارت واحد + جلساته |
| POST | `/api/cards/{code}/disable` | تعطيل |
| POST | `/api/cards/{code}/enable` | تفعيل |
| DELETE | `/api/cards/{code}` | حذف |
| GET | `/api/active` | المتصلين دلوقتي |
| POST | `/api/active/{mac}/kick` | قطع عميل |
| GET | `/api/settings` | إعدادات صفحة الدخول |
| PUT | `/api/settings` | حفظ `{net_name,phone,note}` |
| GET | `/api/backup` | نسخة كاملة من الكروت والبروفايلات |

## صفحة الدخول (openNDS FAS)

- `GET /fas` و `GET /` — صفحة الكود.
- `POST /login` — فورم `fas` + `t` + `code`. الـ `t` تذكرة بتطلع في صفحة `GET /fas` وبتنتهي بعد 5 دقايق، والطلب لازم ييجي من نفس IP العميل اللي في البلوب، وإلا بيرجع 403.

## أمثلة

```sh
curl -s -H "X-Token: SECRET" http://192.168.1.1:8080/api/stats
curl -s -H "X-Token: SECRET" -X POST http://192.168.1.1:8080/api/cards/batch \
  -d '{"profile_id":"p_xxx","count":40,"batch":"4 ديسمبر","note":"","code_len":8}'
```
