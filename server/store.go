package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type Profile struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	DownKbps     int     `json:"down_kbps"`
	UpKbps       int     `json:"up_kbps"`
	SessionMin   int     `json:"session_min"`
	UptimeMin    int     `json:"uptime_min"`
	DataMB       int     `json:"data_mb"`
	ValidityDays int     `json:"validity_days"`
	SharedUsers  int     `json:"shared_users"`
	Price        float64 `json:"price"`
	CreatedAt    int64   `json:"created_at"`
}

type Card struct {
	Code      string `json:"code"`
	ProfileID string `json:"profile_id"`
	Batch     string `json:"batch"`
	Note      string `json:"note"`
	CreatedAt int64  `json:"created_at"`
	FirstUsed int64  `json:"first_used"`
	UsedSec   int64  `json:"used_sec"`
	UsedBytes int64  `json:"used_bytes"`
	Disabled  bool   `json:"disabled"`
	// آخر تجديدات: الاستهلاك اللي اتصفّر ووقت التجديد (آخر 10)
	Renewals []Renewal `json:"renewals,omitempty"`
}

type Renewal struct {
	At        int64  `json:"at"`
	UsedSec   int64  `json:"used_sec"`
	UsedBytes int64  `json:"used_bytes"`
	By        string `json:"by,omitempty"`
}

type Session struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	MAC       string `json:"mac"`
	IP        string `json:"ip"`
	Start     int64  `json:"start"`
	LastSeen  int64  `json:"last_seen"`
	LastSec   int64  `json:"last_sec"`
	LastBytes int64  `json:"last_bytes"`
	LimitSec  int64  `json:"limit_sec"`
	LimitByts int64  `json:"limit_bytes"`
	SnapSec   int64  `json:"snap_sec"`
	SnapBytes int64  `json:"snap_bytes"`
	Seen      bool   `json:"seen"`       // ظهر في ndsctl مرة واحدة على الأقل
	MissCount int    `json:"miss_count"` // دورات متتالية مش ظاهر فيها
	RateUp    int    `json:"rate_up"`
	RateDown  int    `json:"rate_down"`
	QuotaUpKB int64  `json:"quota_up_kb"`
	QuotaDnKB int64  `json:"quota_dn_kb"`
	Active    bool   `json:"active"`
	Ended     int64  `json:"ended"`
	// ReconnectAt: إحنا اللي قطعناه من openNDS عشان يرجع يمر على صفحة المتبقي
	// (ميزة -reconnect). الجلسة بتفضل مفتوحة والكارت مش بيضيع، ولو رجع بيدخل
	// على صفحة المتبقي بدل فورم الدخول.
	ReconnectAt int64 `json:"reconnect_at,omitempty"`
}

type DB struct {
	Version  int                 `json:"version"`
	Profiles []Profile           `json:"profiles"`
	Cards    map[string]*Card    `json:"cards"`
	Sessions map[string]*Session `json:"sessions"`
	Settings Settings            `json:"settings"`
}

type Settings struct {
	NetName      string `json:"net_name"`
	Phone        string `json:"phone"`
	Note         string `json:"note"`
	CardTemplate int    `json:"card_template"` // 1, 2 or 3 — شكل الكارت المطبوع
	// تصميم البوابة المخصص (HTML كامل). فاضي = التصميم الافتراضي.
	PortalLogin  string `json:"portal_login"`
	PortalStatus string `json:"portal_status"`
	PortalPrices string `json:"portal_prices"`
	// قفل الطرفية من التطبيق (المستخدم اللي مش عايز /api/exec متاح)
	ExecDisabled bool `json:"exec_disabled"`
}

type Store struct {
	recoveredFromBackup bool
	mu                  sync.Mutex
	path                string
	db                  DB
	dirty               bool
	lastErr             string
	cardCount           int   // عدد الكروت آخر مرة اتكتبت على القرص
	lastSnap            int64 // آخر نسخة أمان مؤرخة
}

func NewStore(path string) (*Store, error) {
	s := &Store{path: path}
	s.db = DB{Version: 1, Cards: map[string]*Card{}, Sessions: map[string]*Session{}}
	b, err := os.ReadFile(path)
	if err != nil {
		// الملف نفسه مش موجود (مش تالف). زمان كنا بنبدأ فاضي ونسكت، وده اللي
		// ضيّع قائمة كروت كاملة. دلوقتي: النسخة الاحتياطية الأول، ولو مفيش،
		// سطر واضح في اللوج عشان تبان من أول دقيقة.
		if bb, berr := os.ReadFile(path + ".bak"); berr == nil {
			if json.Unmarshal(bb, &s.db) == nil {
				s.recoveredFromBackup = true
				s.dirty = true
				log.Printf("تحذير: %s مش موجود — اشتغلت من النسخة الاحتياطية %s.bak", path, path)
			}
		}
		if !s.recoveredFromBackup {
			log.Printf("تحذير: مفيش قاعدة بيانات على %s — بدأت بقاعدة فاضية", path)
		}
	} else if uerr := json.Unmarshal(b, &s.db); uerr != nil {
		ok := false
		if bb, berr := os.ReadFile(path + ".bak"); berr == nil {
			if json.Unmarshal(bb, &s.db) == nil {
				ok = true
				s.recoveredFromBackup = true
			}
		}
		if !ok {
			return nil, fmt.Errorf("قاعدة البيانات تالفة: %w", uerr)
		}
	}
	if s.db.Cards == nil {
		s.db.Cards = map[string]*Card{}
	}
	if s.db.Sessions == nil {
		s.db.Sessions = map[string]*Session{}
	}
	if len(s.db.Profiles) == 0 {
		s.db.Profiles = seedProfiles()
		s.dirty = true
	}
	if s.db.Settings.NetName == "" {
		s.db.Settings.NetName = "شبكة الواي فاي"
		s.dirty = true
	}
	s.cardCount = len(s.db.Cards)
	if s.dirty {
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func seedProfiles() []Profile {
	now := time.Now().Unix()
	return []Profile{
		{ID: "p-1g-day", Name: "1 جيجا / يوم", DownKbps: 10240, UpKbps: 4096, SessionMin: 1440, UptimeMin: 1440, DataMB: 1024, ValidityDays: 1, SharedUsers: 1, Price: 10, CreatedAt: now},
		{ID: "p-2g-week", Name: "2 جيجا / أسبوع", DownKbps: 25600, UpKbps: 8192, SessionMin: 720, UptimeMin: 4320, DataMB: 2048, ValidityDays: 7, SharedUsers: 1, Price: 15, CreatedAt: now},
		{ID: "p-10g-month", Name: "10 جيجا / شهر", DownKbps: 51200, UpKbps: 16384, SessionMin: 1440, UptimeMin: 14400, DataMB: 10240, ValidityDays: 30, SharedUsers: 2, Price: 100, CreatedAt: now},
	}
}

func (s *Store) saveLocked() error {
	// حماية من الفقدان: قبل أي حفظ هيقلل عدد الكروت بشكل فاضح، أو كل ساعة،
	// بنكتب نسخة مؤرخة — عشان أي حالة بايظة يبقى ليها رجوع مش 30 ثانية بس.
	now := time.Now().Unix()
	drop := s.cardCount > 0 && len(s.db.Cards) < s.cardCount &&
		s.cardCount-len(s.db.Cards) >= 5 && len(s.db.Cards)*10 < s.cardCount*7
	if drop || now-s.lastSnap > 3600 {
		s.snapshotLocked()
		s.lastSnap = now
	}
	tmp := s.path + ".tmp"
	b, err := json.MarshalIndent(&s.db, "", " ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if _, statErr := os.Stat(s.path); statErr == nil {
		if berr := os.Rename(s.path, s.path+".bak"); berr != nil {
			log.Printf("تحذير: مش قادر أعمل نسخة احتياطية %s.bak: %v", s.path, berr)
		}
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	s.cardCount = len(s.db.Cards)
	s.dirty = false
	return nil
}

// snapshotLocked: نسخة مؤرخة من قاعدة البيانات جنبها، وآخر 20 نسخة بس.
// بناخد نسخة الملف اللي على القرص (آخر حالة سليمة) مش اللي في الذاكرة،
// عشان لما الحفظ الجديد يقلل الكروت تفضل النسخة فيها الكروت القديمة.
func (s *Store) snapshotLocked() {
	b, err := os.ReadFile(s.path)
	if err != nil {
		if len(s.db.Cards) == 0 {
			return // قاعدة فاضية جديدة: مفيش حاجة تستاهل نسخة
		}
		b, err = json.MarshalIndent(&s.db, "", " ")
		if err != nil {
			return
		}
	}
	name := fmt.Sprintf("%s.snap-%d", s.path, time.Now().Unix())
	if werr := os.WriteFile(name, b, 0o600); werr != nil {
		log.Printf("تحذير: مش قادر أكتب نسخة أمان %s: %v", name, werr)
		return
	}
	log.Printf("نسخة أمان من قاعدة البيانات: %s", name)
	s.pruneSnapshotsLocked()
}

func (s *Store) pruneSnapshotsLocked() {
	dir := filepath.Dir(s.path)
	base := filepath.Base(s.path) + ".snap-"
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	names := make([]string, 0, len(ents))
	for _, e := range ents {
		if !e.IsDir() && strings.HasPrefix(e.Name(), base) {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names) // الاسم فيه التوقيت، فالترتيب من الأقدم للأحدث
	for len(names) > 20 {
		_ = os.Remove(filepath.Join(dir, names[0]))
		names = names[1:]
	}
}

func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked()
}

// ---------------- profiles ----------------

func (s *Store) Profiles() []Profile {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Profile, len(s.db.Profiles))
	copy(out, s.db.Profiles)
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt < out[j].CreatedAt })
	return out
}

func (s *Store) Profile(id string) (Profile, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.db.Profiles {
		if p.ID == id {
			return p, true
		}
	}
	return Profile{}, false
}

// MaxClientKbps هو أقصى سرعة للعميل الواحد (100 ميجا). الإجمالي بيحدده خط الإنترنت نفسه.
const MaxClientKbps = 100 * 1024

func (s *Store) UpsertProfile(p Profile) (Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(p.Name) == "" {
		return Profile{}, errors.New("اسم البروفايل مطلوب")
	}
	if len([]rune(p.Name)) > 60 {
		return Profile{}, errors.New("اسم البروفايل طويل أوي (60 حرف كحد أقصى)")
	}
	if p.DownKbps < 0 || p.UpKbps < 0 || p.SessionMin < 0 || p.UptimeMin < 0 || p.DataMB < 0 || p.ValidityDays < 0 {
		return Profile{}, errors.New("القيم مش ممكن تكون بالسالب")
	}
	if p.DownKbps > MaxClientKbps || p.UpKbps > MaxClientKbps {
		return Profile{}, fmt.Errorf("أقصى سرعة للعميل %d ميجا (التحميل والرفع)", MaxClientKbps/1024)
	}
	if p.SharedUsers <= 0 {
		p.SharedUsers = 1
	}
	if p.ID == "" {
		p.ID = "p-" + randToken(6)
		p.CreatedAt = time.Now().Unix()
		s.db.Profiles = append(s.db.Profiles, p)
	} else {
		found := false
		for i := range s.db.Profiles {
			if s.db.Profiles[i].ID == p.ID {
				if p.CreatedAt == 0 {
					p.CreatedAt = s.db.Profiles[i].CreatedAt
				}
				s.db.Profiles[i] = p
				found = true
				break
			}
		}
		if !found {
			p.CreatedAt = time.Now().Unix()
			s.db.Profiles = append(s.db.Profiles, p)
		}
	}
	return p, s.saveLocked()
}

func (s *Store) DeleteProfile(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.db.Cards {
		if c.ProfileID == id {
			return errors.New("البروفايل عليه كروت، امسح الكروت الأول أو غيّر بروفايلها")
		}
	}
	out := s.db.Profiles[:0]
	for _, p := range s.db.Profiles {
		if p.ID != id {
			out = append(out, p)
		}
	}
	s.db.Profiles = out
	return s.saveLocked()
}

// ---------------- cards ----------------

// normalizeCode: المفتاح المخزّن للكود. بيوحّد الأرقام العربية واللاتينية
// وبيصلّح الأخطاء الشائعة في القراءة: O مكان 0، و I/L مكان 1.
func normalizeCode(c string) string {
	c = strings.ToUpper(strings.TrimSpace(c))
	c = strings.Map(func(r rune) rune {
		switch {
		case r >= '٠' && r <= '٩': // ٠-٩
			return '0' + (r - '٠')
		case r >= '۰' && r <= '۹': // ۰-۹ فارسی
			return '0' + (r - '۰')
		}
		return r
	}, c)
	c = strings.ReplaceAll(c, " ", "")
	c = strings.ReplaceAll(c, "-", "")
	c = strings.ReplaceAll(c, "–", "")
	c = strings.ReplaceAll(c, "O", "0")
	c = strings.ReplaceAll(c, "I", "1")
	c = strings.ReplaceAll(c, "L", "1")
	return c
}

func (s *Store) Card(code string) (*Card, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.db.Cards[normalizeCode(code)]
	if !ok {
		return nil, false
	}
	cp := *c
	return &cp, true
}

func (s *Store) CardCountByProfile(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, c := range s.db.Cards {
		if c.ProfileID == id {
			n++
		}
	}
	return n
}

type CardFilter struct {
	Q       string
	Exact   string
	Batch   string
	Status  string
	Profile string
	Limit   int
	Offset  int
}

type CardView struct {
	Card
	ProfileName string `json:"profile_name"`
	Status      string `json:"status"`
	RemainSec   int64  `json:"remain_sec"`
	RemainBytes int64  `json:"remain_bytes"`
	ExpiresAt   int64  `json:"expires_at"`
}

func cardStatus(c *Card, p Profile, now int64) string {
	if c.Disabled {
		return "disabled"
	}
	if p.ValidityDays > 0 && c.FirstUsed > 0 && now > c.FirstUsed+int64(p.ValidityDays)*86400 {
		return "expired"
	}
	if p.UptimeMin > 0 && c.UsedSec >= int64(p.UptimeMin)*60 {
		return "used"
	}
	if p.DataMB > 0 && c.UsedBytes >= int64(p.DataMB)*1024*1024 {
		return "used"
	}
	if c.FirstUsed == 0 {
		return "new"
	}
	return "active"
}

func remainSec(c *Card, p Profile) int64 {
	if p.UptimeMin <= 0 {
		return -1
	}
	r := int64(p.UptimeMin)*60 - c.UsedSec
	if r < 0 {
		return 0
	}
	return r
}

func remainBytes(c *Card, p Profile) int64 {
	if p.DataMB <= 0 {
		return -1
	}
	r := int64(p.DataMB)*1024*1024 - c.UsedBytes
	if r < 0 {
		return 0
	}
	return r
}

func (s *Store) Cards(f CardFilter) ([]CardView, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Unix()
	pm := map[string]Profile{}
	for _, p := range s.db.Profiles {
		pm[p.ID] = p
	}
	q := normalizeCode(f.Q)
	out := make([]CardView, 0, 32)
	for _, c := range s.db.Cards {
		if f.Exact != "" && normalizeCode(c.Code) != normalizeCode(f.Exact) {
			continue
		}
		if f.Batch != "" && c.Batch != f.Batch {
			continue
		}
		p := pm[c.ProfileID]
		st := cardStatus(c, p, now)
		if f.Status != "" && f.Status != "all" && st != f.Status {
			continue
		}
		if f.Profile != "" && f.Profile != "all" && c.ProfileID != f.Profile {
			continue
		}
		if q != "" && !strings.Contains(normalizeCode(c.Code), q) && !strings.Contains(c.Batch, f.Q) && !strings.Contains(c.Note, f.Q) {
			continue
		}
		v := CardView{Card: *c, ProfileName: p.Name, Status: st, RemainSec: remainSec(c, p), RemainBytes: remainBytes(c, p)}
		if p.ValidityDays > 0 && c.FirstUsed > 0 {
			v.ExpiresAt = c.FirstUsed + int64(p.ValidityDays)*86400
		}
		out = append(out, v)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	total := len(out)
	if f.Offset > 0 {
		if f.Offset >= len(out) {
			return []CardView{}, total
		}
		out = out[f.Offset:]
	}
	if f.Limit > 0 && len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, total
}

const codeAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

func randToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		for i := range b {
			b[i] = byte(time.Now().UnixNano() >> (i * 3))
		}
	}
	for i := range b {
		b[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}
	return string(b)
}

// CardCodeLen: طول كود الكارت بالأرقام. 8 أرقام عشوائية، من غير حروف ولا شرطة.
const CardCodeLen = 8

func newCardCode() string {
	b := make([]byte, CardCodeLen)
	if _, err := rand.Read(b); err != nil {
		// احتياطي: لو العشوائية فشلت لأي سبب
		for i := range b {
			b[i] = byte(time.Now().UnixNano() >> (i * 3) % 10)
		}
	}
	for i := range b {
		b[i] = '0' + b[i]%10
	}
	return string(b)
}

func (s *Store) GenerateCards(profileID string, count int, batch, note string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if count <= 0 || count > 5000 {
		return nil, errors.New("العدد لازم يكون بين 1 و 5000")
	}
	// الكود 8 أرقام ثابتة (من غير طول متغيّر)
	ok := false
	for _, p := range s.db.Profiles {
		if p.ID == profileID {
			ok = true
		}
	}
	if !ok {
		return nil, errors.New("البروفايل مش موجود")
	}
	if len([]rune(batch)) > 60 {
		return nil, errors.New("اسم الدفعة طويل أوي (60 حرف كحد أقصى)")
	}
	if len([]rune(note)) > 200 {
		return nil, errors.New("الملاحظة طويلة أوي (200 حرف كحد أقصى)")
	}
	now := time.Now().Unix()
	var codes []string
	for i := 0; i < count; i++ {
		var code string
		for tries := 0; tries < 200; tries++ {
			code = newCardCode()
			if _, exists := s.db.Cards[normalizeCode(code)]; !exists {
				break
			}
			code = ""
		}
		if code == "" {
			return nil, errors.New("مش قادر أولد أكواد جديدة، جرب تاني")
		}
		s.db.Cards[normalizeCode(code)] = &Card{Code: code, ProfileID: profileID, Batch: batch, Note: note, CreatedAt: now}
		codes = append(codes, code)
	}
	return codes, s.saveLocked()
}

// ImportCards adds existing printed codes (keeps their text as-is).
func (s *Store) ImportCards(profileID string, codes []string, note string) (added, updated, skipped []string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ok := false
	for _, p := range s.db.Profiles {
		if p.ID == profileID {
			ok = true
		}
	}
	if !ok {
		return nil, nil, nil, errors.New("البروفايل مش موجود")
	}
	if len(codes) == 0 {
		return nil, nil, nil, errors.New("مفيش أكواد")
	}
	if len(codes) > 5000 {
		return nil, nil, nil, errors.New("أقصى عدد في المرة 5000 كود")
	}
	now := time.Now().Unix()
	for _, raw := range codes {
		code := strings.ToUpper(strings.TrimSpace(raw))
		if code == "" {
			continue
		}
		key := normalizeCode(code)
		if c, exists := s.db.Cards[key]; exists {
			// كارت موجود: بنحدّث باقته وملاحظته بس لو لسه ما استخدمش.
			// كارت اشتغل أو عليه استهلاك ما بنلمسوش — ده كارت عميل مدفوع،
			// وتغيير باقته في نص الجلسة بيكسر حدوده. بيترجع في «موجود».
			if c.FirstUsed == 0 && (c.ProfileID != profileID || (note != "" && c.Note != note)) {
				c.ProfileID = profileID
				if note != "" {
					c.Note = note
				}
				updated = append(updated, code)
				continue
			}
			skipped = append(skipped, code)
			continue
		}
		s.db.Cards[key] = &Card{Code: code, ProfileID: profileID, Batch: "مستورد", Note: note, CreatedAt: now}
		added = append(added, code)
	}
	return added, updated, skipped, s.saveLocked()
}

// RenewCard: بيفتح الكارت من جديد — استهلاك صفر وصلاحية من دلوقتي.
func (s *Store) RenewCard(code string, now int64, by string) (*Card, error) {
	code = normalizeCode(code)
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.db.Cards[code]
	if !ok {
		return nil, errors.New("الكارت مش موجود")
	}
	for _, sess := range s.db.Sessions {
		if sess.Code == code && sess.Active {
			sess.Active = false
			sess.Ended = now
		}
	}
	// نسجّل الاستهلاك القديم قبل التصفير، عشان التجديد مايمسحش أثر البيع
	c.Renewals = append(c.Renewals, Renewal{At: now, UsedSec: c.UsedSec, UsedBytes: c.UsedBytes, By: by})
	if len(c.Renewals) > 10 {
		c.Renewals = c.Renewals[len(c.Renewals)-10:]
	}
	log.Printf("تجديد الكارت %s من %s: استهلاك قبل التصفير %d ثانية / %d بايت", code, by, c.UsedSec, c.UsedBytes)
	c.UsedSec = 0
	c.UsedBytes = 0
	c.FirstUsed = now
	c.Disabled = false
	s.dirty = true
	_ = s.saveLocked()
	cp := *c
	return &cp, nil
}

func (s *Store) SetCardDisabled(code string, disabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.db.Cards[normalizeCode(code)]
	if !ok {
		return errors.New("الكارت مش موجود")
	}
	c.Disabled = disabled
	return s.saveLocked()
}

func (s *Store) DeleteCard(code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := normalizeCode(code)
	if _, ok := s.db.Cards[key]; !ok {
		return errors.New("الكارت مش موجود")
	}
	for _, ss := range s.db.Sessions {
		if ss.Active && normalizeCode(ss.Code) == key {
			return errors.New("الكارت متصل دلوقتي — اقطعه الأول")
		}
	}
	delete(s.db.Cards, key)
	return s.saveLocked()
}

// ---------------- sessions ----------------

func (s *Store) ActiveSessions() []Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Session, 0, 8)
	for _, ss := range s.db.Sessions {
		if ss.Active {
			out = append(out, *ss)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start > out[j].Start })
	return out
}

func (s *Store) SessionsFor(code string) []Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Session, 0, 8)
	for _, ss := range s.db.Sessions {
		if ss.Active && normalizeCode(ss.Code) == normalizeCode(code) {
			out = append(out, *ss)
		}
	}
	return out
}

// MarkSeen: الجهاز ظهر في ndsctl — الجلسة بقت مؤكدة. connected=false معناها إنه
// ظاهر بس لسه Preauthenticated (واقف على البوابة من غير نت): علامة ReconnectAt
// بتفضل، لأن الجهاز اللي قفلناه إحنا ممكن يفضل في قايمة openNDS بالحالة دي.
func (s *Store) MarkSeen(sessionID string, connected bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ss, ok := s.db.Sessions[sessionID]; ok {
		ss.Seen = true
		ss.MissCount = 0
		if connected {
			ss.ReconnectAt = 0
		}
	}
}

// MarkMissing: الجلسة مش ظاهرة في ndsctl في الدورة دي. بترجع true لو لازم تتقفل:
// بعد ما تكون اتشافت مرة (الجهاز خرج فعلاً)، أو بعد grace دورات من غير ما تشوفها
// (عشان الـ poll ميجريش ورا openNDS قبل ما يوثّق الجهاز ويحوّل الكارت لمجانية).
func (s *Store) MarkMissing(sessionID string, grace int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	ss, ok := s.db.Sessions[sessionID]
	if !ok {
		return false
	}
	if ss.Seen {
		return true
	}
	ss.MissCount++
	return ss.MissCount >= grace
}

func (s *Store) ActiveSessionByMAC(mac string) (*Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ss := range s.db.Sessions {
		if ss.Active && strings.EqualFold(ss.MAC, mac) {
			cp := *ss
			return &cp, true
		}
	}
	return nil, false
}

// SetReconnect: بنعلّم إن الجهاز خرج وإحنا اللي قفلناه في openNDS عشان يرجع
// على صفحة المتبقي. الـ reconcile بيسيب الجلسة مفتوحة بعد العلامة دي.
func (s *Store) SetReconnect(sessionID string, now int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ss, ok := s.db.Sessions[sessionID]; ok {
		ss.ReconnectAt = now
		s.dirty = true
	}
}

// ClearReconnect: الجهاز بيتأكد تاني دلوقتي، فجلسته بترجع تتحسب جهاز متصل من
// اللحظة دي من غير ما نستنى دورة الـpoll.
func (s *Store) ClearReconnect(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ss, ok := s.db.Sessions[sessionID]; ok && ss.ReconnectAt != 0 {
		ss.ReconnectAt = 0
		s.dirty = true
	}
}

// LastSessionByMAC: آخر جلسة للجهاز حتى لو اتقفلت. بنستخدمها عشان الكارت اللي
// خلص (أو الجلسة اللي اتقفلت) تظهر لصاحبها صفحة المتبقي بصفر وزر كارت جديد،
// مش فورم فاضي ولا صفحة بيضا.
func (s *Store) LastSessionByMAC(mac string) (*Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var best *Session
	for _, ss := range s.db.Sessions {
		if !strings.EqualFold(ss.MAC, mac) {
			continue
		}
		if best == nil || ss.Start > best.Start {
			cp := *ss
			best = &cp
		}
	}
	if best == nil {
		return nil, false
	}
	return best, true
}

// LoginCard validates a card for a client and opens a session record.
// ErrBadCode: كود غلط أو مش موجود. ده الغلط الوحيد اللي بيتحسب في حد المحاولات.
var ErrBadCode = errors.New("الكود غلط")

func (s *Store) LoginCard(code, mac, ip string, now int64) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.db.Cards[normalizeCode(code)]
	if !ok {
		return Session{}, ErrBadCode
	}
	p := Profile{}
	found := false
	for _, pp := range s.db.Profiles {
		if pp.ID == c.ProfileID {
			p = pp
			found = true
		}
	}
	if !found {
		return Session{}, errors.New("بروفايل الكارت مش موجود")
	}
	st := cardStatus(c, p, now)
	switch st {
	case "disabled":
		return Session{}, errors.New("الكارت متوقف")
	case "expired":
		return Session{}, errors.New("الكارت انتهت صلاحيته")
	case "used":
		return Session{}, errors.New("الكارت خلص")
	case "empty":
		return Session{}, errors.New("الكارت خلص")
	}
	// shared users
	// الجلسة اللي قفلناها إحنا في openNDS لصفحة المتبقي (ReconnectAt > 0) مش
	// جهاز متصل، دي سجل عشان صاحبها يشوف رصيده — فمش بتتحسب.
	active := 0
	var parked []*Session
	for _, ss := range s.db.Sessions {
		if !ss.Active || normalizeCode(ss.Code) != normalizeCode(c.Code) || strings.EqualFold(ss.MAC, mac) {
			continue
		}
		if ss.ReconnectAt > 0 {
			parked = append(parked, ss)
			continue
		}
		active++
	}
	if p.SharedUsers > 0 && active >= p.SharedUsers {
		return Session{}, errors.New("الكارت مستخدم على جهاز تاني")
	}
	// بس لو سبناها مفتوحة، الجهاز القديم كان هيرجع يتأكد منها على طول ويبقى
	// الكارت شغال على أجهزة أكتر من المسموح. فبنقفل الأقدم لحد ما الجهاز
	// الجديد يبقى له مكان؛ ولو القديم رجع بيعدّي على نفس فحص عدد الأجهزة.
	if p.SharedUsers > 0 {
		sort.Slice(parked, func(i, j int) bool { return parked[i].ReconnectAt < parked[j].ReconnectAt })
		for len(parked) > 0 && active+len(parked) >= p.SharedUsers {
			parked[0].Active = false
			parked[0].Ended = now
			parked = parked[1:]
		}
	}
	// close any stale session for this mac
	for _, ss := range s.db.Sessions {
		if ss.Active && strings.EqualFold(ss.MAC, mac) {
			ss.Active = false
			ss.Ended = now
		}
	}
	limitSec := int64(p.SessionMin) * 60
	if rs := remainSec(c, p); rs >= 0 && (limitSec == 0 || rs < limitSec) {
		limitSec = rs
	}
	limitBytes := remainBytes(c, p)
	if limitBytes < 0 {
		limitBytes = 0
	}
	// السرعة والداتا بتتقسم على جلسات الكارت المفتوحة في نفس الوقت،
	// فكارت على جهازين مش بياخد ضعف السرعة ولا ضعف الداتا.
	share := int64(active + 1)
	quotaKB := int64(0)
	if limitBytes > 0 {
		quotaKB = limitBytes / 1024 / share
		if quotaKB < 1 {
			quotaKB = 1 // مش بنبعت صفر أبدًا لكارت لسه فيه داتا
		}
	}
	rateUp := p.UpKbps
	rateDown := p.DownKbps
	if share > 1 {
		if rateUp > 0 {
			rateUp = int(int64(rateUp) / share)
			if rateUp < 64 {
				rateUp = 64
			}
		}
		if rateDown > 0 {
			rateDown = int(int64(rateDown) / share)
			if rateDown < 64 {
				rateDown = 64
			}
		}
	}
	if c.FirstUsed == 0 {
		c.FirstUsed = now
	}
	sess := &Session{
		ID:        randToken(10),
		Code:      c.Code,
		MAC:       strings.ToUpper(mac),
		IP:        ip,
		Start:     now,
		LastSeen:  now,
		LimitSec:  limitSec,
		LimitByts: limitBytes,
		RateUp:    rateUp,
		RateDown:  rateDown,
		QuotaUpKB: quotaKB,
		QuotaDnKB: quotaKB,
		Active:    true,
		Seen:      false,
	}
	s.db.Sessions[sess.ID] = sess
	if err := s.saveLocked(); err != nil {
		return Session{}, err
	}
	return *sess, nil
}

// ApplyUsage takes the raw cumulative counters from ndsctl and adds only the
// difference from the last snapshot stored on the session, so a service restart
// (or a procd respawn) never recounts a session.
func (s *Store) ApplyUsage(sessionID string, rawSec, rawBytes int64, now int64) (code string, exhausted bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ss, ok := s.db.Sessions[sessionID]
	if !ok {
		return "", false
	}
	ss.LastSeen = now
	if rawSec < 0 {
		rawSec = 0
	}
	if rawBytes < 0 {
		rawBytes = 0
	}
	secs := rawSec - ss.SnapSec
	bytes := rawBytes - ss.SnapBytes
	if secs < 0 {
		secs = rawSec // جلسة جديدة في openNDS لنفس الجهاز
	}
	if bytes < 0 {
		bytes = rawBytes
	}
	ss.SnapSec = rawSec
	ss.SnapBytes = rawBytes
	ss.LastSec += secs
	ss.LastBytes += bytes
	c, ok := s.db.Cards[normalizeCode(ss.Code)]
	if !ok {
		return ss.Code, false
	}
	c.UsedSec += secs
	c.UsedBytes += bytes
	s.dirty = true
	p := Profile{}
	for _, pp := range s.db.Profiles {
		if pp.ID == c.ProfileID {
			p = pp
		}
	}
	ex := false
	// ضمان من عندنا: لو openNDS ادانا وقت أطول من المفروض (مسار الـ cidfile بيضرب
	// في 60)، إحنا بنقفل عند حد الجلسة الحقيقي. مدة الجلسة في الجلسة نفسها.
	if ss.LimitSec > 0 && ss.LastSec >= ss.LimitSec {
		ex = true
	}
	if p.UptimeMin > 0 && c.UsedSec >= int64(p.UptimeMin)*60 {
		ex = true
	}
	if p.DataMB > 0 && c.UsedBytes >= int64(p.DataMB)*1024*1024 {
		ex = true
	}
	return ss.Code, ex
}

func (s *Store) CloseSession(sessionID string, now int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ss, ok := s.db.Sessions[sessionID]; ok {
		ss.Active = false
		ss.Ended = now
		s.dirty = true
	}
}

func (s *Store) SessionByMACAny(mac string) (*Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ss := range s.db.Sessions {
		if ss.Active && strings.EqualFold(ss.MAC, mac) {
			cp := *ss
			return &cp, true
		}
	}
	return nil, false
}

func (s *Store) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Settings
}

func (s *Store) SetSettings(st Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.db.Settings = st
	return s.saveLocked()
}

func (s *Store) Stats() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Unix()
	m := map[string]int{"total": 0, "new": 0, "active": 0, "used": 0, "expired": 0, "disabled": 0, "online": 0}
	pm := map[string]Profile{}
	for _, p := range s.db.Profiles {
		pm[p.ID] = p
	}
	for _, c := range s.db.Cards {
		m["total"]++
		m[cardStatus(c, pm[c.ProfileID], now)]++
	}
	for _, ss := range s.db.Sessions {
		if ss.Active {
			m["online"]++
		}
	}
	return m
}
