package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // قاعدة مناطق الوقت جوّه البرنامج: الراوتر مابيبهاش
)

var version = "1.0.0"

// listenWithFallback: لو العنوان المتظبط مش موجود (مثلاً الـ LAN IP اتغيّر)،
// بنسمع على 127.0.0.1 بدل ما الخدمة تقع و procd يفضل يعيد تشغيلها.
func listenWithFallback(addr string) (net.Listener, string, error) {
	ln, err := net.Listen("tcp", addr)
	if err == nil {
		return ln, addr, nil
	}
	firstErr := err
	_, port, perr := net.SplitHostPort(addr)
	if perr != nil {
		port = "8080"
	}
	fallback := "127.0.0.1:" + port
	ln2, err2 := net.Listen("tcp", fallback)
	if err2 != nil {
		return nil, "", fmt.Errorf("%v — والبديل %s فشل كمان: %v", firstErr, fallback, err2)
	}
	log.Printf("تحذير: مش قادر أسمع على %s (%v) — بسمع على %s", addr, firstErr, fallback)
	return ln2, fallback, nil
}

func main() {
	var (
		apiAddr   = flag.String("api", "127.0.0.1:8080", "عنوان واجهة البرنامج (LAN بس)")
		fasAddr   = flag.String("fas", ":2080", "عنوان صفحة الدخول (openNDS FAS)")
		dbPath    = flag.String("db", "/etc/hotspotd/cards.db.json", "ملف قاعدة الكروت")
		token     = flag.String("token", "", "كلمة سر البرنامج")
		ndsctl    = flag.String("ndsctl", "/usr/sbin/ndsctl", "مسار ndsctl")
		pollSecs  = flag.Int("poll", 20, "كل كام ثانية يقرأ المتصلين")
		ndsConf   = flag.String("opennds-conf", "/etc/config/opennds", "ملف إعدادات openNDS (منه بنقرأ faskey)")
		tokenFile = flag.String("token-file", "", "ملف فيه كلمة سر البرنامج (0600) — أفضل من -token")
		neighMode = flag.String("neigh", "on", "التحقق من جدول الجيران: on/off")
		adminMAC  = flag.String("admin-mac", "", "لو متحدد: اللوحة بتقبل الجهاز ده بس (127.0.0.1 دايمًا مسموح)")
		liveSecs  = flag.Int("live", 1, "كل كام ثانية ناخد عيّنة سرعة لكل متصل (0 = مقفول)")
		reconnOn  = flag.String("reconnect", "off", "صفحة المتبقي في كل reconnect: on/off")
		fdbCmd    = flag.String("fdb-cmd", "bridge monitor fdb", "أمر مراقبة خروج الأجهزة من الشبكة")
	)
	flag.Parse()

	log.SetFlags(log.LstdFlags)
	log.Printf("hotspotd %s", version)

	if *tokenFile != "" {
		b, ferr := os.ReadFile(*tokenFile)
		if ferr != nil {
			log.Fatalf("مش قادر أقرأ ملف كلمة السر %s: %v", *tokenFile, ferr)
		}
		*token = strings.TrimSpace(string(b))
		if st, serr := os.Stat(*tokenFile); serr == nil && st.Mode().Perm()&0o077 != 0 {
			log.Printf("تحذير: ملف كلمة السر %s مفتوح لأكتر من المالك (%v)", *tokenFile, st.Mode().Perm())
		}
	}
	if *token == "" {
		*token = os.Getenv("HOTSPOTD_TOKEN")
	}
	if *token == "" {
		log.Fatal("لازم تحدد كلمة سر البرنامج بـ -token-file (أو -token)")
	}

	store, err := NewStore(*dbPath)
	if err != nil {
		// ملف تالف: بنبعده ونبدأ بملف جديد بدل ما الخدمة تفضل تعيد التشغيل
		bad := *dbPath + ".corrupt-" + time.Now().Format("20060102-150405")
		if rerr := os.Rename(*dbPath, bad); rerr != nil {
			log.Printf("تحذير: مش قادر أبعد الملف التالف: %v", rerr)
		}
		log.Printf("قاعدة البيانات كانت تالفة (%v) — اتنقلت لـ %s وبنبدأ من جديد", err, bad)
		store, err = NewStore(*dbPath)
		if err != nil {
			log.Fatalf("مش قادر أفتح قاعدة البيانات: %v", err)
		}
	}
	if store.recoveredFromBackup {
		log.Printf("قاعدة البيانات اترجعت من النسخة الاحتياطية (.bak)")
	}

	nds := &NDS{Path: *ndsctl, Dump: "/tmp/hotspotd-clients.json"}

	srv := &Server{store: store, nds: nds, token: *token, version: version, live: newLiveMeter()}
	if *neighMode != "off" {
		srv.neigh = lookupNeighborMAC
	}
	if m := strings.TrimSpace(*adminMAC); m != "" {
		if nm, ok := normalizeMAC(m); !ok {
			// قيمة غلط ماتوقّفش الخدمة (ولا البوابة): بنكمل من غير قفل ونقول في اللوج
			log.Printf("تحذير: admin-mac غلط (%q) فالقفل مش شغال. صلّحه: sh install.sh --admin-mac AA:BB:CC:DD:EE:FF أو off", m)
		} else {
			srv.adminMAC = nm
			srv.adminNeigh = lookupNeighborMAC
			log.Printf("لوحة الإدارة بتقبل الجهاز %s بس (و127.0.0.1)", nm)
		}
	}
	srv.faskey, srv.fasSecure = readOpenNDSConfig(*ndsConf)
	if srv.faskey == "" {
		log.Printf("تحذير: مش لاقي faskey في %s — صفحة الدخول هتشتغل بس من غير hash openNDS", *ndsConf)
	} else {
		log.Printf("openNDS: faskey مقروء (fas_secure_enabled=%d)", srv.fasSecure)
	}

	apiMux := http.NewServeMux()
	srv.routesAPI(apiMux)

	fasMux := http.NewServeMux()
	srv.routesFAS(fasMux)

	apiSrv := &http.Server{Addr: *apiAddr, Handler: logRequests(apiMux), ReadHeaderTimeout: 10 * time.Second}
	fasSrv := &http.Server{Addr: *fasAddr, Handler: logRequests(fasMux), ReadHeaderTimeout: 10 * time.Second}

	go func() {
		ln, addr, lerr := listenWithFallback(*apiAddr)
		if lerr != nil {
			log.Fatalf("واجهة البرنامج مش قادرة تفتح: %v", lerr)
		}
		log.Printf("واجهة البرنامج على %s", addr)
		if err := apiSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Fatalf("واجهة البرنامج وقفت: %v", err)
		}
	}()
	go func() {
		ln, addr, lerr := listenWithFallback(*fasAddr)
		if lerr != nil {
			log.Fatalf("صفحة الدخول مش قادرة تفتح: %v", lerr)
		}
		log.Printf("صفحة الدخول على %s", addr)
		if err := fasSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Fatalf("صفحة الدخول وقفت: %v", err)
		}
	}()

	if strings.EqualFold(strings.TrimSpace(*reconnOn), "on") {
		if _, lerr := exec.LookPath("bridge"); lerr != nil {
			log.Printf("تحذير: أمر bridge مش موجود — صفحة المتبقي مش هتظهر في كل reconnect. الحل: opkg install bridge")
		} else {
			srv.reconnect = true
			srv.present = macOnBridge
			go srv.reconnectLoop(*fdbCmd)
			// شبكة أمان: قراءة الجدول كل ٣ ثواني لو المراقبة مابعتتش أحداث
			go srv.pollFDB(3 * time.Second)
			log.Printf("صفحة المتبقي في كل reconnect: شغالة")
		}
	}

	go srv.pollLoop(time.Duration(*pollSecs) * time.Second)
	// عيّنة سرعة كل متصل: قراءة بس من ndsctl، مفيش أي تغيير على أي عميل
	if *liveSecs > 0 {
		go srv.liveLoop(time.Duration(*liveSecs) * time.Second)
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = apiSrv.Shutdown(ctx)
	_ = fasSrv.Shutdown(ctx)
	if err := store.Save(); err != nil {
		log.Printf("تحذير: الحفظ فشل: %v", err)
	}
	log.Print("قفل")
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if r.URL.Path != "/health" {
			log.Printf("%s %s %s %s", r.RemoteAddr, r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
		}
	})
}

// readOpenNDSConfig: بيقرأ faskey و fas_secure_enabled من /etc/config/opennds
// (UCI) أو من ملف بصيغة shell. مستخدمينه عشان نرجّع الـ hash اللي openNDS
// بيستناه في fas_secure_enabled=1.
func readOpenNDSConfig(path string) (string, int) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", 0
	}
	key := ""
	secure := 1
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(strings.TrimSpace(line))
		if len(f) < 2 {
			continue
		}
		name := f[0]
		val := strings.Trim(f[1], "'\"")
		switch name {
		case "option", "list":
			if len(f) < 3 {
				continue
			}
			name = f[1]
			val = strings.Trim(f[2], "'\"")
		}
		switch name {
		case "faskey", "FASKEY":
			key = val
		case "fas_secure_enabled", "FAS_SECURE_ENABLED":
			if n, err := strconv.Atoi(val); err == nil {
				secure = n
			}
		}
	}
	return key, secure
}
