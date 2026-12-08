# نظام كروت الواي فاي على OpenWrt

بديل عملي لـ MikroTik Hotspot + User Manager، بيشتغل على راوتر OpenWrt عادي:
بوابة دخول للعميل (openNDS) + برنامج كروت صغير على الراوتر + تطبيق ويندوز للإدارة.

```
العميل ──► openNDS (بوابة الدخول)  ──►  hotspotd (كروت + بروفايلات + محاسبة)
                                            ▲
                                     تطبيق ويندوز (LAN)
```

## المكوّنات

| المكوّن | إيه هو | فين |
|---|---|---|
| `openwrt/`, `install.sh` | تسطيب openNDS وربطه بصفحة الدخول | على الراوتر |
| `server/` | `hotspotd` — خدمة Go صغيرة: كروت، بروفايلات، متصلين، حدود | على الراوتر (binary جاهز في Releases) |
| `app/` | تطبيق ويندوز وأندرويد (Flutter) — تبويبات زي Winbox | على جهازك أو موبايلك |

## المطابقة مع MikroTik

| MikroTik | هنا |
|---|---|
| Hotspot > Users | تاب «الكروت» (اسم/كود الكارت) |
| Hotspot > User Profiles (rate-limit, session-timeout, uptime limit, validity, shared-users) | تاب «البروفايلات» بنفس المعاني |
| Hotspot > Active | تاب «المتصلين» + زر قطع |
| User Manager > vouchers / batches | تاب «توليد كروت» + طباعة A4 (40 كارت/ورقة، 4×10، 46×25مم، أبيض وأسود) |
| Disabled / expired users | حالة الكارت: جديد / نشط / خلص / معطل / منتهي |
| Total time + bytes per user | بيتجمع على الكارت عبر كل الجلسات |
| `/ip hotspot active remove` | زر «قطع» |
| on-login scripts / walled garden per profile | مش متاح — شوف [docs/GAPS.md](docs/GAPS.md) |

## التسطيب

```sh
ssh root@192.168.1.1
sh install.sh          # ينزّل آخر نسخة من Releases ويظبط كل حاجة
```

بعدها بتفتح تطبيق ويندوز. عنوان الجهاز بيتلاقى لوحده زي Winbox: التطبيق بيلف على
الشبكة ويسأل كل جهاز، والراوتر اللي عليه الخدمة بيرد — فمش لازم تكتب IP. لو حبيت
تغيّره بعدين، زرار «دوّر عليه» جنب خانة العنوان بيلاقيه من جديد. اللي هتكتبه بس
هو كلمة السر اللي طلعتلك.

الدليل السريع (من الصفر لكروت مطبوعة): [docs/QUICKSTART-AR.md](docs/QUICKSTART-AR.md)

التفاصيل خطوة بخطوة: [docs/INSTALL-AR.md](docs/INSTALL-AR.md)

## الحدود اللي لازم تعرفها

- الحدود التراكمية (جيجات / وقت كلي) بتنفّذها الخدمة كل ~20 ثانية، مش لحظي زي RouterOS.
- **لازم** `flow_offloading` يبقى مقفول، وإلا السرعة والحدود مش هتتحكم.
- السرعة بتتحسب لكل كارت على حدة؛ مجموع الـ 1 جيجا بيتوزع على العملاء المتصلين.
- `shared-users` (عدد الأجهزة لنفس الكارت) بيتحقق عند الدخول — ممكن يعدّي واحد زيادة في نفس اللحظة.
- مفيش `idle-timeout` ولا `mac-cookie` ولا RADIUS. التفاصيل في [docs/GAPS.md](docs/GAPS.md).

## API

مختصر في [docs/API.md](docs/API.md). كل الطلبات بتحتاج هيدر `X-Token`.

## بناء النسخ

GitHub Actions (`.github/workflows/build.yml`) بيبني:
- `hotspotd-linux-amd64` / `-arm64` / `-armv7`
- `HotspotManager-windows.zip`

على أي tag بادئ بـ `v` بينزل release بيهم.
