package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

var version = "1.0.0"

func main() {
	var (
		apiAddr  = flag.String("api", ":8080", "عنوان واجهة البرنامج")
		fasAddr  = flag.String("fas", ":2080", "عنوان صفحة الدخول (openNDS FAS)")
		dbPath   = flag.String("db", "/etc/hotspotd/cards.db.json", "ملف قاعدة الكروت")
		token    = flag.String("token", "", "كلمة سر البرنامج")
		ndsctl   = flag.String("ndsctl", "/usr/sbin/ndsctl", "مسار ndsctl")
		pollSecs = flag.Int("poll", 20, "كل كام ثانية يقرأ المتصلين")
	)
	flag.Parse()

	log.SetFlags(log.LstdFlags)
	log.Printf("hotspotd %s", version)

	if *token == "" {
		*token = os.Getenv("HOTSPOTD_TOKEN")
	}
	if *token == "" {
		log.Fatal("لازم تحدد كلمة سر البرنامج بـ -token")
	}

	store, err := NewStore(*dbPath)
	if err != nil {
		log.Fatalf("مشكلة في قاعدة البيانات: %v", err)
	}

	nds := &NDS{Path: *ndsctl}

	srv := &Server{store: store, nds: nds, token: *token, version: version}

	apiMux := http.NewServeMux()
	srv.routesAPI(apiMux)

	fasMux := http.NewServeMux()
	srv.routesFAS(fasMux)

	apiSrv := &http.Server{Addr: *apiAddr, Handler: logRequests(apiMux), ReadHeaderTimeout: 10 * time.Second}
	fasSrv := &http.Server{Addr: *fasAddr, Handler: logRequests(fasMux), ReadHeaderTimeout: 10 * time.Second}

	go func() {
		log.Printf("واجهة البرنامج على %s", *apiAddr)
		if err := apiSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("واجهة البرنامج وقفت: %v", err)
		}
	}()
	go func() {
		log.Printf("صفحة الدخول على %s", *fasAddr)
		if err := fasSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("صفحة الدخول وقفت: %v", err)
		}
	}()

	go srv.pollLoop(time.Duration(*pollSecs) * time.Second)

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
