#!/usr/bin/env python3
"""End-to-end test of hotspotd against a stub ndsctl (no router needed)."""
import base64, io, json, os, re, shutil, subprocess, sys, time, urllib.parse, urllib.request, urllib.response

API = "http://127.0.0.1:18080"
FAS = "http://127.0.0.1:12080"
TOKEN = "test-secret"
STUB = os.environ.get("STUB_NDSCTL", "/tmp/stub/ndsctl")
# السكربت الوهمي بيتسطّب لوحده عشان التست يشتغل من أي مكان (ومع CI)
_HERE = os.path.dirname(os.path.abspath(__file__))
os.makedirs(os.path.dirname(STUB), exist_ok=True)
shutil.copyfile(os.path.join(_HERE, "stub_ndsctl.sh"), STUB)
os.chmod(STUB, 0o755)
BIN = os.environ.get("HOTSPOTD_BIN", "/tmp/hotspotd")
# `ip` وهمي: التحقق من جدول الجيران بيفضل شغال زي على الراوتر بالظبط
STUB_BIN = "/tmp/stub/bin"
os.makedirs(STUB_BIN, exist_ok=True)
shutil.copyfile(os.path.join(_HERE, "stub_ip.sh"), os.path.join(STUB_BIN, "ip"))
os.chmod(os.path.join(STUB_BIN, "ip"), 0o755)
NEIGH = "/tmp/stub/neigh.txt"
LAST = {"mac": ""}
STATE = "/tmp/stub/clients.json"
CALLS = "/tmp/stub/calls.log"
DB = "/tmp/stub/test.db.json"
fails = []

class KeepRedirect(urllib.request.HTTPRedirectHandler):
    """hotspotd بيحوّل لـ openNDS بـ 302 مباشر (مفيش صفحة وسطانية). مانتبعش
    التحويل (openNDS مش موجود هنا): بنرجّع الـ Location نفسه كجسم الرد."""
    def http_error_302(self, req, fp, code, msg, headers):
        loc = headers.get("Location", "")
        return urllib.response.addinfourl(io.BytesIO(loc.encode()), headers, req.full_url, 200)
    http_error_303 = http_error_302

urllib.request.install_opener(urllib.request.build_opener(KeepRedirect))

def decode_custom(page):
    """بيقرا custom من الرابط ويفك url-encode، زي binauth.sh: خام الأول، وbase64url احتياطي."""
    m = re.search(r'custom=([^"&\s>]+)', page)
    if not m:
        return None
    v = urllib.parse.unquote(m.group(1))
    if "hc1" in v:
        return v
    try:
        raw = base64.urlsafe_b64decode(v + "=" * (-len(v) % 4)).decode()
        if "hc1" in raw:
            return raw
    except Exception:
        pass
    return v

def check(name, cond, extra=""):
    print(("PASS  " if cond else "FAIL  ") + name + (("  " + str(extra)) if (extra and not cond) else ""))
    if not cond:
        fails.append(name)

def api(path, method="GET", body=None, token=TOKEN):
    req = urllib.request.Request(API + path, method=method)
    if token:
        req.add_header("X-Token", token)
    data = None
    if body is not None:
        data = json.dumps(body).encode()
        req.add_header("Content-Type", "application/json")
    try:
        with urllib.request.urlopen(req, data, timeout=10) as r:
            return r.status, json.loads(r.read().decode())
    except urllib.error.HTTPError as e:
        return e.code, json.loads(e.read().decode())

def fas_get(mac, ip="127.0.0.1", origin="http://example.com/", gw=True, authdir=False, form=False):
    set_neigh(ip, mac)
    # openNDS 11 مع fas_secure_enabled=1 مش بيبعت authdir خالص
    gwp = ", gatewayaddress=192.168.1.1:2050" if gw else ""
    if authdir:
        gwp += ", authdir=/opennds_auth/"
    raw = "clientip=%s, clientmac=%s, gatewayname=test, hid=abc123%s, originurl=%s, clientif=br-lan" % (ip, mac, gwp, origin)
    b = base64.b64encode(raw.encode()).decode()
    # form=True: زي ما العميل بيدوس «دخول بكارت» (الجهاز اللي عنده جلسة شغالة
    # بياخد صفحة المتبقي، والفورم بيطلع بـ?login=1).
    url = FAS + "/fas?fas=" + urllib.parse.quote(b) + ("&login=1" if form else "")
    with urllib.request.urlopen(url, timeout=10) as r:
        page = r.read().decode()
    m = re.search(r'name="t" value="([^"]+)"', page)
    return b, page, (m.group(1) if m else "")

def fas_post(b, code, ticket="", ip="127.0.0.1"):
    """يرجع (status, html) — مش بيرمي استثناء على 403."""
    set_neigh(ip, LAST["mac"])
    data = urllib.parse.urlencode({"fas": b, "code": code, "t": ticket}).encode()
    req = urllib.request.Request(FAS + "/login", data=data, method="POST")
    req.add_header("Content-Type", "application/x-www-form-urlencoded")
    try:
        with urllib.request.urlopen(req, timeout=10) as r:
            return r.status, r.read().decode()
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode()

def fas_login(b, code, ticket=""):
    return fas_post(b, code, ticket)[1]

def login(mac, code, ip="127.0.0.1", origin="http://example.com/", gw=True, form=True):
    """GET التذكرة ثم POST بالكود — زي المتصفح بالظبط.

    form=True افتراضيًا: الفلو ده بيسجّل كروت على أجهزة، وبعضها ليه جلسة شغالة
    من خطوة قبلها، والجهاز اللي عنده جلسة بياخد صفحة المتبقي مش الفورم. سلوك
    صفحة المتبقي في reconnect ليه اختبار مخصوص تحت.
    """
    b, _page, t = fas_get(mac, ip, origin, gw, form=form)
    return fas_post(b, code, t, ip)[1]

def stub(*args):
    return subprocess.run([STUB] + list(args), capture_output=True, text=True).stdout

def calls():
    return open(CALLS).read() if os.path.exists(CALLS) else ""

NDSCONF = "/tmp/stub/opennds.conf"

def write_ndsconf():
    with open(NDSCONF, "w") as f:
        f.write("config opennds 'opennds'\n\toption faskey 'testfaskey123'\n\toption fas_secure_enabled '1'\n")

def set_neigh(ip, mac):
    """نسجّل في جدول الجيران الوهمي إن الـ ip ده تابع للـ mac."""
    LAST["mac"] = mac
    lines = []
    if os.path.exists(NEIGH):
        lines = [l for l in open(NEIGH).read().splitlines() if l.split()[:1] != [ip]]
    lines.append("%s %s" % (ip, mac))
    with open(NEIGH, "w") as f:
        f.write("\n".join(lines) + "\n")

def reset():
    for p in (STATE, CALLS, DB, NEIGH):
        if os.path.exists(p):
            os.remove(p)

def check_neighbor_gate(env):
    """تشغيل حقيقي للبرنامج مع -neigh on: بلوب مزوّر لازم يترفض."""
    api_port, fas_port = "18081", "12081"
    proc = subprocess.Popen([BIN, "-api", "127.0.0.1:" + api_port, "-fas", "127.0.0.1:" + fas_port,
                             "-db", DB + ".neigh", "-token", TOKEN, "-ndsctl", STUB,
                             "-poll", "3", "-opennds-conf", NDSCONF],
                            stdout=subprocess.PIPE, stderr=subprocess.STDOUT, env=env)
    try:
        time.sleep(1.2)
        raw = "clientip=127.0.0.1, clientmac=AA:11:22:33:44:55, gatewayname=test, hid=forge, gatewayaddress=192.168.1.1, authdir=/opennds_auth/, originurl=http://x/, clientif=br-lan"
        blob = base64.b64encode(raw.encode()).decode()
        url = "http://127.0.0.1:%s/fas?fas=%s" % (fas_port, urllib.parse.quote(blob))
        code = 0
        try:
            with urllib.request.urlopen(url, timeout=15) as r:
                code = r.status
        except urllib.error.HTTPError as e:
            code = e.code
        check("real binary refuses forged MAC on GET (neigh on)", code == 403, code)
        data = urllib.parse.urlencode({"fas": blob, "code": "12345678", "t": "x"}).encode()
        req = urllib.request.Request("http://127.0.0.1:%s/login" % fas_port, data=data, method="POST")
        req.add_header("Content-Type", "application/x-www-form-urlencoded")
        pcode = 0
        try:
            with urllib.request.urlopen(req, timeout=15) as r:
                pcode = r.status
        except urllib.error.HTTPError as e:
            pcode = e.code
        check("real binary refuses forged MAC on POST (neigh on)", pcode == 403, pcode)
    finally:
        proc.terminate()
        try:
            proc.wait(timeout=10)
        except Exception:
            proc.kill()


def main():
    reset()
    write_ndsconf()
    env = dict(os.environ, PATH=STUB_BIN + ":/usr/local/go/bin:" + os.environ.get("PATH", ""), STUB_NEIGH_FILE=NEIGH)
    proc = subprocess.Popen([BIN, "-api", ":18080", "-fas", ":12080",
                             "-db", DB, "-token", TOKEN, "-ndsctl", STUB, "-poll", "3", "-opennds-conf", NDSCONF],
                            stdout=subprocess.PIPE, stderr=subprocess.STDOUT, env=env)
    try:
        time.sleep(1.2)
        # 1 ping
        st, r = api("/api/ping")
        check("ping + token", st == 200 and r.get("ok") and r["stats"]["total"] == 0, r)
        check("ping without token refused", api("/api/ping", token="")[0] == 401)
        # 2 profiles seeded
        st, r = api("/api/profiles")
        profs = [x["profile"] for x in r["profiles"]]
        check("3 seed profiles", len(profs) == 3, [p["name"] for p in profs])
        p1 = [p for p in profs if p["data_mb"] == 1024][0]
        # 3 new profile
        st, r = api("/api/profiles", "POST", {"name": "ساعة سريعة", "down_kbps": 15000, "up_kbps": 5000,
                                              "session_min": 60, "uptime_min": 60, "data_mb": 0,
                                              "validity_days": 3, "shared_users": 1, "price": 5})
        check("create profile", st == 200 and r["profile"]["name"] == "ساعة سريعة", r)
        pfast = r["profile"]["id"]
        # 4 batch of cards
        st, r = api("/api/cards/batch", "POST", {"profile_id": p1["id"], "count": 40, "batch": "اختبار", "note": "تست"})
        codes = r.get("codes", [])
        check("batch 40 cards", st == 200 and len(codes) == 40, len(codes))
        check("code format 8 digits", all(len(c) == 8 and c.isdigit() for c in codes), codes[:3])
        check("no letters in new codes", all(c.isdigit() for c in codes), codes[:3])
        check("codes unique", len(set(codes)) == 40)
        code = codes[0]
        # 5 list + filter
        st, r = api("/api/cards?limit=10")
        check("list cards total 40", r["total"] == 40 and len(r["cards"]) == 10, r.get("total"))
        st, r = api("/api/cards?q=" + code)
        check("search by code", r["total"] == 1 and r["cards"][0]["status"] == "new", r)
        # 6 FAS page
        b, page, ticket = fas_get("A4:2B:8C:11:03:9F")
        check("fas form page", "كود الكارت" in page and "اتصل" in page)
        # 7 wrong code
        page = fas_login(b, "XXXX-XXXX", ticket)
        check("wrong code rejected", "الكود غلط" in page)
        # 7ب P0-1: POST من غير تذكرة مرفوض
        st_bad, _ = fas_post(b, code, "")
        check("POST without ticket refused (P0-1)", st_bad == 403, st_bad)
        # 7ج P0-1: تذكرة صادرة لجهاز تاني مش بتنفع
        b_other, _p, t_other = fas_get("AA:BB:CC:00:00:99")
        st_other, _ = fas_post(b, code, t_other)
        check("ticket bound to its own client (P0-1)", st_other == 403, st_other)
        # 7د: originurl بـ javascript: ممنوع
        _b3, page3, t3 = fas_get("AA:BB:CC:00:00:98", origin="javascript:alert(1)")
        check("javascript: origin not used in href", "javascript:" not in page3, page3[:120])
        # 8 correct code
        page = login("A4:2B:8C:11:03:9F", code)
        # بعد الدخول مفيش صفحة نجاح ثابتة: بنحوّل على openNDS وهو بيرجّع
        # العميل على صفحة المتبقي (/status?ok=1)
        check("login redirects to status page", "status%3Fok%3D1" in page, page[:200])
        # reconnect: نفس الجهاز يرجع صفحة الدخول وعنده جلسة شغالة -> صفحة
        # المتبقي بزر «كمل» ومفيش أي تأكيد تلقائي؛ الضغط على «كمل» هو اللي بيأكد
        rb, page_re, rt = fas_get("A4:2B:8C:11:03:9F")
        check("reconnect shows balance + كمل, no auto auth",
              'action="/resume"' in page_re and "status%3Fok%3D1" not in page_re
              and 'http-equiv="refresh"' not in page_re, page_re[:200])
        set_neigh("127.0.0.1", "A4:2B:8C:11:03:9F")
        req_r = urllib.request.Request(FAS + "/resume", method="POST",
                                       data=urllib.parse.urlencode({"fas": rb, "t": rt}).encode())
        req_r.add_header("Content-Type", "application/x-www-form-urlencoded")
        with urllib.request.urlopen(req_r, timeout=10) as r:
            page_kml = r.read().decode()
        check("كمل re-auths and lands on status page", "status%3Fok%3D1" in page_kml, page_kml[:200])
        # المسار الأساسي: redirect لـ openNDS بالـ rhid والحدود في custom
        check("redirect to openNDS authdir", "http://192.168.1.1:2050/opennds_auth/?tok=" in page, page[:300])
        check("redirect carries rhid tok", "tok=" in page and len(page) > 0)
        dec = decode_custom(page)
        check("redirect carries custom limits", dec is not None and dec.startswith("hc1|")
              and dec.split("|")[1] == code and len(dec.split("|")) == 7, dec)
        auth_line = [l for l in calls().splitlines() if l.startswith("AUTH")]
        check("no ndsctl auth on the openNDS path", len(auth_line) == 0, auth_line)
        # openNDS هو اللي وثّق الجهاز: بنحاكيه في الستَب
        stub("addclient", "A4:2B:8C:11:03:9F")
        # 9 card now active + first_used set
        st, r = api("/api/cards?q=" + code)
        c = r["cards"][0]
        check("card active after login", c["status"] == "active" and c["first_used"] > 0, c["status"])
        # 10 active list
        st, r = api("/api/active")
        check("active list has 1", len(r["active"]) == 1 and r["active"][0]["code"] == code, r["active"])
        # 11 usage accounting
        stub("setusage", "A4:2B:8C:11:03:9F", "600000", "5000")   # 600 MB down, 5 MB up
        time.sleep(4.5)
        st, r = api("/api/cards?q=" + code)
        c = r["cards"][0]
        used_mb = c["used_bytes"] / (1024 * 1024)
        check("usage counted ~605 MB", 590 <= used_mb <= 620, round(used_mb, 1))
        check("remaining ~419 MB", 400 <= c["remain_bytes"] / (1024 * 1024) <= 440, c["remain_bytes"])
        # 12 exhaust the card -> auto deauth
        stub("setusage", "A4:2B:8C:11:03:9F", "1100000", "5000")
        time.sleep(4.5)
        deauths = [l for l in calls().splitlines() if l.startswith("DEAUTH")]
        check("auto deauth when card exhausted", len(deauths) >= 1, deauths)
        st, r = api("/api/cards?q=" + code)
        check("card marked used", r["cards"][0]["status"] == "used", r["cards"][0]["status"])
        page = login("A4:2B:8C:11:03:9F", code)
        check("used card cannot login again", "خلص" in page, page[:120])
        # 13 kick by api
        code2 = codes[1]
        page = login("AA:BB:CC:DD:EE:01", code2)
        check("second card login", "status%3Fok%3D1" in page, page[:160])
        stub("addclient", "AA:BB:CC:DD:EE:01")
        st, r = api("/api/active")
        macs = [a["mac"] for a in r["active"]]
        check("two macs active", "AA:BB:CC:DD:EE:01" in macs, macs)
        st, r = api("/api/active/AA:BB:CC:DD:EE:01/kick", "POST", {})
        check("kick ok", st == 200 and r.get("ok"), r)
        st, r = api("/api/active")
        check("kicked mac gone", all(a["mac"] != "AA:BB:CC:DD:EE:01" for a in r["active"]), r["active"])
        # 14 shared users = 1 (fresh card, first device stays connected)
        code3 = codes[3]
        page = login("AA:BB:CC:DD:EE:06", code3)
        check("shared-users: first device ok", "status%3Fok%3D1" in page, page[:120])
        stub("addclient", "AA:BB:CC:DD:EE:06")
        page = login("AA:BB:CC:DD:EE:07", code3)
        check("shared-users: second device blocked", "جهاز تاني" in page, page[:150])
        # 15 disable card
        st, r = api("/api/cards/%s/disable" % codes[2], "POST", {})
        check("disable card", st == 200)
        page = login("AA:BB:CC:DD:EE:03", codes[2])
        check("disabled card blocked", "متوقف" in page, page[:150])
        st, r = api("/api/cards/%s/enable" % codes[2], "POST", {})
        check("enable card", st == 200)
        # 15b race exploit: POST without following the redirect, wait out the grace,
        # the session closes, then openNDS authenticates the device anyway.
        # It must be deauthed, not given free internet on a closed card.
        orphan_mac = "AA:BB:CC:00:77:01"
        code4 = codes[4]
        _bo, _po, to = fas_get(orphan_mac)
        fas_post(_bo, code4, to)
        time.sleep(18)  # poll = 5s (الحد الأدنى) × 3 دورات + هامش
        # ndsctl auth/deauth بتاخد الـMAC بحروف صغيرة، فبنقارن من غير حساسية لحالة الحروف
        deauth_needle = ("deauth " + orphan_mac).lower()
        before = calls().lower().count(deauth_needle)
        stub("addclient", orphan_mac)
        time.sleep(8)
        check("orphan client deauthed (race closed)",
              calls().lower().count(deauth_needle) > before, calls()[-200:])
        st, r = api("/api/active")
        check("orphan mac not in active list",
              all(a["mac"] != orphan_mac for a in r["active"]), r["active"])

        # 16 import old codes
        st, r = api("/api/cards/import", "POST", {"profile_id": pfast, "codes": ["8YAN-PSY9", "9K3M-Q7XD", code], "note": "قديم"})
        check("import 2 new + 1 skipped", r["added_count"] == 2 and len(r["skipped"]) == 1, r)
        st, r = api("/api/cards?q=8YAN")
        check("imported code found", r["total"] == 1, r)
        # 17 time-limited profile: session timeout = remaining uptime
        page = login("AA:BB:CC:DD:EE:04", "8YAN-PSY9")
        check("imported card logs in", "status%3Fok%3D1" in page, page[:160])
        stub("addclient", "AA:BB:CC:DD:EE:04")
        # احتياطي: بلوب من غير gatewayaddress -> ndsctl auth
        code_fb = codes[5]
        page = login("AA:BB:CC:DD:EE:09", code_fb, gw=False)
        check("fallback login works", "تم الاتصال" in page, page[:150])
        # ndsctl auth/deauth بتاخد الـMAC بحروف صغيرة (openNDS بيتطابق كده بس)
        fb = [l for l in calls().splitlines() if l.startswith("AUTH") and "aa:bb:cc:dd:ee:09" in l.lower()]
        check("ndsctl auth on the fallback path", len(fb) == 1, fb)
        parts = fb[0].split()
        check("fallback auth up=4096 down=10240", parts[3] == "4096" and parts[4] == "10240", parts)
        check("fallback auth quota not zero", parts[5] == "1048576" and parts[6] == "1048576", parts)
        check("fallback auth custom carries limits", parts[7].startswith("hc1|"), parts)
        auth2 = [l for l in calls().splitlines() if l.startswith("AUTH") and "8YAN-PSY9" not in l]
        # 18 settings
        st, r = api("/api/settings", "PUT", {"net_name": "شبكة النور", "phone": "01000000000", "note": "اكتب الكود"})
        check("save settings", st == 200 and r["settings"]["net_name"] == "شبكة النور")
        b2, page, _t2 = fas_get("AA:BB:CC:DD:EE:05")
        check("fas shows net name", "شبكة النور" in page)
        # 18ب صفحات البوابة الجديدة + الملفات + الطرفية + تصميم البوابة
        try:
            with urllib.request.urlopen(FAS + "/prices", timeout=10) as r:
                prices_page = r.read().decode()
            check("prices page", "الباقات" in prices_page and "السعر" in prices_page)
            with urllib.request.urlopen(FAS + "/status", timeout=10) as r:
                status_page = r.read().decode()
            check("status page needs a code or a session", "كود الكارت" in status_page)
        except Exception as e:
            check("prices/status pages", False, e)
        st, r = api("/api/exec", "POST", {"cmd": "echo مرحبا"})
        check("exec runs a command", st == 200 and "مرحبا" in r.get("output", "") and r.get("code") == 0, r)
        st, r = api("/api/exec", "POST", {"cmd": "exit 7"})
        check("exec returns exit code", st == 200 and r.get("code") == 7, r)
        # التايم أوت لازم يقتل الأمر فعلًا (كان sleep 30 بيرجع بعد 30 ثانية)
        t0 = time.time()
        st, r = api("/api/exec", "POST", {"cmd": "sleep 30", "timeout_sec": 2})
        el = time.time() - t0
        check("exec timeout kills the command", st == 200 and el < 8 and r.get("code") == 124,
              {"secs": round(el, 1), "code": r.get("code")})
        fdir = "/tmp/stub/files"
        os.makedirs(fdir, exist_ok=True)
        with open(os.path.join(fdir, "hello.txt"), "w") as f:
            f.write("router file")
        st, r = api("/api/files?path=" + urllib.parse.quote(fdir))
        check("files list", st == 200 and any(e["name"] == "hello.txt" for e in r.get("entries", [])), r)
        st, r = api("/api/files/mkdir", "POST", {"path": fdir + "/sub"})
        check("files mkdir", st == 200 and os.path.isdir(fdir + "/sub"), r)
        st, r = api("/api/files/delete", "POST", {"path": fdir + "/sub"})
        check("files delete empty dir", st == 200 and not os.path.exists(fdir + "/sub"), r)
        st, r = api("/api/files/mkdir", "POST", {"path": "/proc/self/nope"})
        check("files refuse writing in /proc", st == 400, st)
        st, r = api("/api/system")
        check("system health", st == 200 and "services" in r, r)
        st, r = api("/api/portal")
        check("portal defaults present", st == 200 and 'name="code"' in r["defaults"]["login"], st)
        st, r = api("/api/portal", "PUT", {"login": "<html>no form</html>"})
        check("portal rejects login page without code field", st == 400, st)
        st, r = api("/api/portal", "PUT",
                    {"login": '<html><form action="/login"><input name="code"></form>{{net}}</html>'})
        check("portal saves custom login", st == 200, r)
        b2, page, _t3 = fas_get("AA:BB:CC:DD:EE:06")
        check("custom login served", "no form" not in page and "شبكة النور" in page)
        st, r = api("/api/portal/reset", "POST", {})
        check("portal reset", st == 200, r)
        st, r = api("/api/cards/disable-expired", "POST", {})
        check("disable expired endpoint", st == 200 and "disabled" in r, r)
        # 19 backup
        st, r = api("/api/backup")
        check("backup dump", st == 200 and r["total"] >= 42, r.get("total"))
        # 20 persistence across restart
        proc.terminate(); proc.wait(timeout=10)
        proc = subprocess.Popen([BIN, "-api", "127.0.0.1:18080", "-fas", "127.0.0.1:12080",
                                 "-db", DB, "-token", TOKEN, "-ndsctl", STUB, "-poll", "3", "-opennds-conf", NDSCONF],
                                stdout=subprocess.PIPE, stderr=subprocess.STDOUT, env=env)
        time.sleep(1.2)
        st, r = api("/api/cards?q=" + code)
        check("cards survive restart", r["total"] == 1 and r["cards"][0]["used_bytes"] > 0, r)
    finally:
        proc.terminate()
        try:
            proc.wait(timeout=10)
        except Exception:
            proc.kill()
    # 21) البصمة الحقيقية: الباينري مع التحقق من جدول الجيران (زي الراوتر)
    check_neighbor_gate(env)
    print("\n%d failed" % len(fails))
    return 1 if fails else 0

if __name__ == "__main__":
    sys.exit(main())
