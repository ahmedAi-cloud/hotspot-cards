package main

import (
	"crypto/subtle"
	"encoding/json"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Server struct {
	store   *Store
	nds     *NDS
	token   string
	version string

	mu        sync.Mutex
	ndsErr    string
	attempts  map[string][]int64
	authFails map[string][]int64
	fasHits   map[string][]int64 // حد صفحة الدخول لكل IP

	neigh func(string) (string, error)

	// قفل اللوحة على جهاز واحد (اختياري، الافتراضي مقفول = مفيش قفل)
	adminMAC   string
	live       *liveMeter // سرعة كل متصل لحظيًا (من عدّادات openNDS)
	adminNeigh func(string) (string, error)
	adminMu    sync.Mutex
	adminCache map[string]time.Time // وقت آخر رفض لكل IP — القبول مش بيتكاش

	orphanMu  sync.Mutex
	orphanLog map[string]int64

	// صفحة المتبقي في كل reconnect (-reconnect on)
	reconnect bool
	present   func(string) (bool, error)
	pendingMu sync.Mutex
	pending   map[string]int64 // MAC -> وقت ما قفلناه عشان يرجع على البوابة
	// MAC -> آخر مرة فتح صفحة المتبقي بنفسه (فيه متصفح): ده مستني يضغط «كمل»،
	// فـreauthPending مايأكدهوش لوحده. نفس قفل pendingMu.
	portalSeen map[string]int64
	absentMu   sync.Mutex
	absent     map[string]int64 // MAC -> وقت ما طلع من جدول البريج (مللي ثانية)

	ticketsMu sync.Mutex
	tickets   map[string]*fasTicket
	faskey    string
	fasSecure int
}

// maxBody: أي طلب JSON أكبر من كده بيترفض بدل ما يتقرأ في الذاكرة
const maxBody = 1 << 20

// decodeJSON: قراءة واحدة منضبطة لكل الهاندلرز — حد للحجم وبس
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"ok": false, "error": msg})
}

func (s *Server) setNdsErr(msg string) {
	s.mu.Lock()
	s.ndsErr = msg
	s.mu.Unlock()
}

func (s *Server) getNdsErr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ndsErr
}

// authOK: التوكن في الهيدر بس. ممنوع من query string عشان ميتسجلش في اللوجات.
func (s *Server) authOK(r *http.Request) bool {
	got := r.Header.Get("X-Token")
	if got == "" {
		got = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	}
	if got == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) == 1
}

// حد لمحاولات كلمة السر الغلط: من غير كده أي حد على الشبكة يقدر يخمّن
// التوكن على بورت 8080 براحته.
const (
	authMaxFails = 10
	authWindowS  = 300
)

func (s *Server) authBlocked(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.authFails == nil {
		return false
	}
	now := time.Now().Unix()
	out := s.authFails[ip][:0]
	for _, t := range s.authFails[ip] {
		if now-t < authWindowS {
			out = append(out, t)
		}
	}
	s.authFails[ip] = out
	return len(out) >= authMaxFails
}

func (s *Server) noteAuthFail(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.authFails == nil {
		s.authFails = map[string][]int64{}
	}
	s.authFails[ip] = append(s.authFails[ip], time.Now().Unix())
}

func (s *Server) clearAuthFail(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.authFails, ip)
}

// normalizeMAC: AA:BB:CC:DD:EE:FF أو بشرطات، بيرجّع بحروف كبيرة وفواصل نقطتين.
func normalizeMAC(m string) (string, bool) {
	hw, err := net.ParseMAC(strings.TrimSpace(m))
	if err != nil || len(hw) != 6 {
		return "", false
	}
	return strings.ToUpper(hw.String()), true
}

// adminAllowed: لو قفل الإدارة شغال، الطلب لازم يجي من MAC الأدمن (من جدول الجيران
// بالـIP) أو من 127.0.0.1. أي فشل في القراءة = رفض (مش سماح). ده بيمنع عميل هوت سبوت
// من استخدام توكن اتلقط؛ الـMAC نفسه ممكن يتزوّر، فالقفل طبقة زيادة مش بديل عن HTTPS.

// adminDenyTTL: الرفض بس بيتكاش، ولوقت قصير. القبول بيتأكد من جدول الجيران في
// كل طلب: لو جهاز الإدارة مشي وDHCP إدا نفس الـIP لجهاز تاني، الجهاز التاني
// ماياخدش 200 من كاش قديم. والكاش للرفض هو اللي بيمنع الفلود: عميل معاه التوكن
// وMAC غلط بياخد 403 من غير ما نشغّل ip neigh في كل طلب.
var adminDenyTTL = 3 * time.Second

// adminCacheMax: أقصى عدد IP في كاش الرفض قبل ما نصفّره (حماية للذاكرة)
const adminCacheMax = 256

func (s *Server) adminAllowed(ip string) bool {
	if s.adminMAC == "" {
		return true
	}
	if pip := net.ParseIP(ip); pip != nil && pip.IsLoopback() {
		return true
	}
	s.adminMu.Lock()
	if at, ok := s.adminCache[ip]; ok {
		if time.Since(at) < adminDenyTTL {
			s.adminMu.Unlock()
			return false
		}
		delete(s.adminCache, ip)
	}
	s.adminMu.Unlock()

	if s.adminLookup(ip) {
		// قبول: من غير كاش، وبيمسح أي رفض قديم للـIP
		s.adminMu.Lock()
		delete(s.adminCache, ip)
		s.adminMu.Unlock()
		return true
	}

	s.adminMu.Lock()
	if s.adminCache == nil || len(s.adminCache) >= adminCacheMax {
		s.adminCache = map[string]time.Time{}
	}
	s.adminCache[ip] = time.Now()
	s.adminMu.Unlock()
	return false
}

func (s *Server) adminLookup(ip string) bool {
	look := s.adminNeigh
	if look == nil {
		look = lookupNeighborMAC
	}
	mac, err := look(ip)
	if err != nil || mac == "" {
		return false
	}
	nm, ok := normalizeMAC(mac)
	return ok && nm == s.adminMAC
}

// authGuard: الحاجز الوحيد لكل مسار محمي (API + الملفات + الطرفية + البوابة).
// قبل كده كان في نسختين: نسخة الـAPI فيها عدّاد المحاولات ونسخة الملفات لأ،
// فـ IP محظور كان لسه بياخد 401 على /api/exec و/api/files ويجرّب بلا حدود.
func (s *Server) authGuard(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := remoteHost(r.RemoteAddr)
		if s.authBlocked(ip) {
			writeErr(w, 429, "محاولات كلمة سر كتير غلط — استنى 5 دقايق")
			return
		}
		if !s.authOK(r) {
			s.noteAuthFail(ip)
			writeErr(w, 401, "كلمة السر غلط")
			return
		}
		// التوكن الأول: عميل من غير توكن مايقدرش يخلّي الراوتر يشغّل ip neigh.
		if !s.adminAllowed(ip) {
			writeErr(w, 403, "الجهاز ده مش جهاز الإدارة المسموح")
			return
		}
		s.clearAuthFail(ip)
		h(w, r)
	}
}

func (s *Server) routesAPI(m *http.ServeMux) {
	guard := s.authGuard

	m.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "version": s.version})
	})

	m.HandleFunc("GET /api/ping", guard(s.handlePing))
	m.HandleFunc("GET /api/stats", guard(s.handleStats))

	m.HandleFunc("GET /api/profiles", guard(s.handleProfilesList))
	m.HandleFunc("POST /api/profiles", guard(s.handleProfileSave))
	m.HandleFunc("PUT /api/profiles/{id}", guard(s.handleProfileSave))
	m.HandleFunc("DELETE /api/profiles/{id}", guard(s.handleProfileDelete))

	m.HandleFunc("GET /api/cards", guard(s.handleCardsList))
	m.HandleFunc("POST /api/cards/batch", guard(s.handleCardsBatch))
	m.HandleFunc("POST /api/cards/import", guard(s.handleCardsImport))
	m.HandleFunc("GET /api/cards/{code}", guard(s.handleCardGet))
	m.HandleFunc("POST /api/cards/{code}/disable", guard(s.handleCardDisable(true)))
	m.HandleFunc("POST /api/cards/{code}/enable", guard(s.handleCardDisable(false)))
	m.HandleFunc("POST /api/cards/{code}/renew", guard(s.handleCardRenew))
	m.HandleFunc("DELETE /api/cards/{code}", guard(s.handleCardDelete))

	m.HandleFunc("GET /api/cards/batch/{batch}", guard(s.handleCardsByBatch))
	m.HandleFunc("GET /api/batches", guard(s.handleBatches))
	m.HandleFunc("GET /api/cards.csv", guard(s.handleCardsCSV))

	m.HandleFunc("GET /api/active", guard(s.handleActive))
	m.HandleFunc("POST /api/active/{mac}/kick", guard(s.handleKick))

	m.HandleFunc("GET /api/settings", guard(s.handleSettingsGet))
	m.HandleFunc("PUT /api/settings", guard(s.handleSettingsSave))
	m.HandleFunc("GET /api/backup", guard(s.handleBackup))
	s.routesFiles(m)
	m.HandleFunc("GET /api/system", guard(s.handleSystem))
	m.HandleFunc("GET /api/report/sales", guard(s.handleSalesReport))
	m.HandleFunc("POST /api/cards/disable-expired", guard(s.handleDisableExpired))
	m.HandleFunc("POST /api/restore", guard(s.handleRestore))
}

func (s *Server) handlePing(w http.ResponseWriter, r *http.Request) {
	_, err := s.nds.Clients()
	ndsOK := err == nil
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	writeJSON(w, 200, map[string]any{
		"ok": true, "version": s.version, "nds_ok": ndsOK, "nds_error": msg,
		"stats": s.store.Stats(), "settings": s.store.Settings(),
	})
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"ok": true, "stats": s.store.Stats()})
}

func (s *Server) handleProfilesList(w http.ResponseWriter, r *http.Request) {
	ps := s.store.Profiles()
	out := make([]map[string]any, 0, len(ps))
	for _, p := range ps {
		out = append(out, map[string]any{"profile": p, "cards": s.store.CardCountByProfile(p.ID)})
	}
	writeJSON(w, 200, map[string]any{"ok": true, "profiles": out})
}

func (s *Server) handleProfileSave(w http.ResponseWriter, r *http.Request) {
	var p Profile
	if err := decodeJSON(w, r, &p); err != nil {
		writeErr(w, 400, "بيانات غلط")
		return
	}
	if id := r.PathValue("id"); id != "" {
		p.ID = id
	}
	saved, err := s.store.UpsertProfile(p)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "profile": saved})
}

func (s *Server) handleProfileDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteProfile(r.PathValue("id")); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleCardsList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}
	if offset < 0 {
		offset = 0
	}
	cards, total := s.store.Cards(CardFilter{
		Q: q.Get("q"), Exact: q.Get("code"), Batch: q.Get("batch"),
		Status: q.Get("status"), Profile: q.Get("profile"),
		Limit: limit, Offset: offset,
	})
	writeJSON(w, 200, map[string]any{"ok": true, "cards": cards, "total": total})
}

func (s *Server) handleCardsBatch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ProfileID string `json:"profile_id"`
		Count     int    `json:"count"`
		Batch     string `json:"batch"`
		Note      string `json:"note"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeErr(w, 400, "بيانات غلط")
		return
	}
	codes, err := s.store.GenerateCards(in.ProfileID, in.Count, in.Batch, in.Note)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "codes": codes, "count": len(codes)})
}

func (s *Server) handleCardsImport(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ProfileID string   `json:"profile_id"`
		Codes     []string `json:"codes"`
		Note      string   `json:"note"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeErr(w, 400, "بيانات غلط")
		return
	}
	added, updated, skipped, err := s.store.ImportCards(in.ProfileID, in.Codes, in.Note)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "added": added, "updated": updated, "skipped": skipped,
		"added_count": len(added), "updated_count": len(updated)})
}

// handleCardsByBatch: إعادة طبع باتش كامل من غير ما البرنامج يفتكر الأكواد في الذاكرة
func (s *Server) handleCardsByBatch(w http.ResponseWriter, r *http.Request) {
	batch := r.PathValue("batch")
	cards, total := s.store.Cards(CardFilter{Batch: batch, Limit: 0})
	if total == 0 {
		writeErr(w, 404, "الباتش مش موجود")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "batch": batch, "cards": cards, "total": total})
}

// handleBatches: الدفعات اللي اتولدت قبل كده، عشان «إعادة طبع دفعة» تبقى من
// قائمة بدل ما يكتب اسم الدفعة بالحرف (الاسم عربي وفيه مسافات، والغلطة فيه
// بتطلع «مفيش كروت بالاسم ده» من غير ما تعرف السبب).
func (s *Server) handleBatches(w http.ResponseWriter, r *http.Request) {
	type batchRow struct {
		Batch       string `json:"batch"`
		Count       int    `json:"count"`
		NewCount    int    `json:"new_count"`
		UsedCount   int    `json:"used_count"`
		ProfileID   string `json:"profile_id"`
		ProfileName string `json:"profile_name"`
		CreatedAt   int64  `json:"created_at"`
	}
	views, _ := s.store.Cards(CardFilter{Limit: 0})
	idx := map[string]*batchRow{}
	out := make([]*batchRow, 0, 8)
	for _, c := range views {
		row := idx[c.Batch]
		if row == nil {
			row = &batchRow{Batch: c.Batch, ProfileID: c.ProfileID, ProfileName: c.ProfileName}
			idx[c.Batch] = row
			out = append(out, row)
		}
		row.Count++
		if c.Status == "new" {
			row.NewCount++
		}
		if c.Status == "used" || c.Status == "expired" {
			row.UsedCount++
		}
		if c.CreatedAt > row.CreatedAt {
			row.CreatedAt = c.CreatedAt
		}
	}
	// الأحدث الأول، والكروت اللي اتولدت من غير اسم دفعة تبقى في الآخر
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Batch == "") != (out[j].Batch == "") {
			return out[j].Batch == ""
		}
		return out[i].CreatedAt > out[j].CreatedAt
	})
	writeJSON(w, 200, map[string]any{"ok": true, "batches": out})
}

func (s *Server) handleCardGet(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	c, ok := s.store.Card(code)
	if !ok {
		writeErr(w, 404, "الكارت مش موجود")
		return
	}
	views, _ := s.store.Cards(CardFilter{Exact: c.Code, Limit: 1})
	var view any
	if len(views) > 0 {
		view = views[0]
	}
	sessions := s.store.SessionsFor(c.Code)
	writeJSON(w, 200, map[string]any{"ok": true, "card": view, "sessions": sessions})
}

func (s *Server) handleCardDisable(disabled bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code := r.PathValue("code")
		if err := s.store.SetCardDisabled(code, disabled); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		if disabled {
			for _, sess := range s.store.SessionsFor(code) {
				// لو القطع فشل منسيبش الجلسة مفتوحة ومحسوبة؛ poll هيحاول تاني
				if err := s.nds.Deauth(sess.MAC); err != nil {
					writeErr(w, 502, "الكارت اتوقف بس مش قادر أقطع الجهاز دلوقتي: "+err.Error())
					return
				}
				s.store.CloseSession(sess.ID, time.Now().Unix())
			}
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	}
}

func (s *Server) handleCardRenew(w http.ResponseWriter, r *http.Request) {
	c, err := s.store.RenewCard(r.PathValue("code"), time.Now().Unix(), remoteHost(r.RemoteAddr))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if mac := r.URL.Query().Get("mac"); mac != "" {
		_ = s.nds.Deauth(mac)
	}
	writeJSON(w, 200, map[string]any{"ok": true, "card": c})
}

func (s *Server) handleCardDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteCard(r.PathValue("code")); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleActive(w http.ResponseWriter, r *http.Request) {
	type row struct {
		Session
		ProfileName string `json:"profile_name"`
		// بيانات الكارت نفسه (مش الجلسة): عشان تبص على المتصل وتعرف فاضل له
		// قد إيه من الباقة من غير ما تروح لتاب الكروت.
		CardUsedBytes   int64 `json:"card_used_bytes"`
		CardRemainBytes int64 `json:"card_remain_bytes"`
		CardRemainSec   int64 `json:"card_remain_sec"`
		CardExpiresAt   int64 `json:"card_expires_at"`
		// السرعة اللحظية (بايت/ثانية) من عدّادات openNDS — بتتحدث كل ثانية
		DownBps int64 `json:"down_bps"`
		UpBps   int64 `json:"up_bps"`
	}
	out := make([]row, 0, 8)
	for _, sess := range s.store.ActiveSessions() {
		name := ""
		rw := row{Session: sess}
		if c, ok := s.store.Card(sess.Code); ok {
			if p, ok := s.store.Profile(c.ProfileID); ok {
				name = p.Name
			}
			if views, _ := s.store.Cards(CardFilter{Exact: c.Code, Limit: 1}); len(views) > 0 {
				v := views[0]
				rw.CardUsedBytes = v.UsedBytes
				rw.CardRemainBytes = v.RemainBytes
				rw.CardRemainSec = v.RemainSec
				rw.CardExpiresAt = v.ExpiresAt
			}
		}
		rw.ProfileName = name
		rw.DownBps, rw.UpBps = s.liveSpeeds(sess.MAC)
		out = append(out, rw)
	}
	writeJSON(w, 200, map[string]any{"ok": true, "active": out, "nds_error": s.getNdsErr()})
}

func (s *Server) handleKick(w http.ResponseWriter, r *http.Request) {
	mac := strings.ToUpper(r.PathValue("mac"))
	if err := s.nds.Deauth(mac); err != nil {
		writeErr(w, 502, "القطع فشل: "+err.Error())
		return
	}
	if sess, ok := s.store.ActiveSessionByMAC(mac); ok {
		s.store.CloseSession(sess.ID, time.Now().Unix())
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"ok": true, "settings": s.store.Settings()})
}

func (s *Server) handleSettingsSave(w http.ResponseWriter, r *http.Request) {
	var st Settings
	if err := decodeJSON(w, r, &st); err != nil {
		writeErr(w, 400, "بيانات غلط")
		return
	}
	if st.CardTemplate < 1 || st.CardTemplate > 3 {
		st.CardTemplate = 3
	}
	// تصميم البوابة بيتغير من /api/portal بس — حفظ الإعدادات مش بيمسحه
	cur := s.store.Settings()
	st.PortalLogin, st.PortalStatus, st.PortalPrices = cur.PortalLogin, cur.PortalStatus, cur.PortalPrices
	if err := s.store.SetSettings(st); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "settings": st})
}

func (s *Server) handleBackup(w http.ResponseWriter, r *http.Request) {
	cards, total := s.store.Cards(CardFilter{Limit: 100000})
	writeJSON(w, 200, map[string]any{
		"ok": true, "version": s.version, "exported_at": time.Now().Unix(),
		"profiles": s.store.Profiles(), "cards": cards, "total": total,
	})
}
