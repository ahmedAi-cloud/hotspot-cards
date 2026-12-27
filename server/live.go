package main

import (
	"strings"
	"sync"
	"time"
)

// live.go: سرعة كل متصل لحظيًا من عدّادات openNDS نفسها.
//
// مفيش أي حاجة جديدة على الراوتر: ndsctl json بيرجّع لكل عميل
// download_this_session و upload_this_session (بايت تراكمي)، فإحنا بناخد عيّنة
// كل ثانية ونحسب الفرق ÷ الزمن. العيّنات في الذاكرة بس، والـ API بيقرأ آخر
// قيمة — من غير أي نداء ndsctl في مسار الطلب، عشان شاشة المتصلين تقدر تسأل
// كل ثانية من غير ما تزحم الراوتر.

type liveSample struct {
	in, out int64 // بايت تراكمي زي ما openNDS بيقوله
	ts      int64 // وقت العيّنة
}

type liveRate struct {
	down, up int64 // بايت/ثانية بعد التنعيم
	ts       int64 // وقت آخر تحديث
	ttl      int64 // الرقم بيفضل صالح قد إيه (ثواني)
}

type liveMeter struct {
	mu    sync.Mutex
	prev  map[string]liveSample
	rates map[string]liveRate
	busy  bool
}

func newLiveMeter() *liveMeter {
	return &liveMeter{prev: map[string]liveSample{}, rates: map[string]liveRate{}}
}

// update: بياخد عيّنة جديدة من عدّادات العملاء ويحسب السرعة.
// الفرق ÷ الوقت الحقيقي بين العيّنتين، وبيتنعّم (40% للجديد) عشان الرقم
// ما يرقصش كل ثانية. العداد اللي بيرجع لورا (جلسة جديدة) بيبدأ من جديد.
func (l *liveMeter) update(clients map[string]ndsClient, now int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.prev == nil {
		l.prev = map[string]liveSample{}
	}
	if l.rates == nil {
		l.rates = map[string]liveRate{}
	}
	present := make(map[string]bool, len(clients))
	for mac, c := range clients {
		m := strings.ToUpper(mac)
		present[m] = true
		in := atoiSafe(c.Download) * 1024 // openNDS بيقول العدّادات بالكيلوبايت
		out := atoiSafe(c.Upload) * 1024
		prev, ok := l.prev[m]
		if ok && now > prev.ts && in >= prev.in && out >= prev.out {
			dt := float64(now - prev.ts)
			dDown := float64(in-prev.in) / dt
			dUp := float64(out-prev.out) / dt
			r := l.rates[m]
			if r.ts == 0 {
				r.down, r.up = int64(dDown), int64(dUp)
			} else {
				r.down = int64(0.4*dDown + 0.6*float64(r.down))
				r.up = int64(0.4*dUp + 0.6*float64(r.up))
			}
			r.ts = now
			r.ttl = max(5, 3*(now-prev.ts)) // العيّنات بتبعد لما العملاء يكتروا
			l.rates[m] = r
		}
		l.prev[m] = liveSample{in: in, out: out, ts: now}
	}
	for m := range l.prev {
		if !present[m] {
			delete(l.prev, m)
			delete(l.rates, m)
		}
	}
}

// speeds: آخر سرعة معروفة لجهاز. لو العيّنة أقدم من 5 ثواني بنرجع صفر
// (الجهاز قطع أو openNDS مش بيرد) — الرقم القديم ما يفضلش شغال على الشاشة.
func (l *liveMeter) speeds(mac string, now int64) (down, up int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	r, ok := l.rates[strings.ToUpper(mac)]
	if !ok {
		return 0, 0
	}
	if now-r.ts > r.ttl {
		return 0, 0
	}
	return r.down, r.up
}

// sampleLive: عيّنة واحدة. بتتخطى نفسها لو اللي قبلها لسه شغال.
func (s *Server) sampleLive() {
	if s.live == nil {
		return
	}
	s.live.mu.Lock()
	if s.live.busy {
		s.live.mu.Unlock()
		return
	}
	s.live.busy = true
	s.live.mu.Unlock()
	defer func() {
		s.live.mu.Lock()
		s.live.busy = false
		s.live.mu.Unlock()
	}()

	clients, err := s.nds.Clients()
	if err != nil {
		return // مفيش رد من openNDS: بنسيب آخر قيم زي ما هي لحد ما تقدم
	}
	s.live.update(clients, time.Now().Unix())
}

// liveSpeeds: للـ API — قراءة من الذاكرة بس، من غير أي نداء خارجي.
func (s *Server) liveSpeeds(mac string) (down, up int64) {
	if s.live == nil {
		return 0, 0
	}
	return s.live.speeds(mac, time.Now().Unix())
}

// liveLoop: عيّنة كل فترة. قراءة بس — مفيش أي نداء بيغيّر حالة عميل.
func (s *Server) liveLoop(every time.Duration) {
	if every < time.Second {
		every = time.Second
	}
	for {
		start := time.Now()
		s.sampleLive()
		// بنريّح openNDS قد ما العيّنة خدت، عشان القطع والتوثيق يلاقوا مكان.
		time.Sleep(max(every, time.Since(start)))
	}
}
