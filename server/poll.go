package main

import (
	"log"
	"time"
)

func (s *Server) pollLoop(every time.Duration) {
	if every < 5*time.Second {
		every = 5 * time.Second
	}
	lastSave := time.Now()
	for {
		time.Sleep(every)
		clients, err := s.nds.Clients()
		if err != nil {
			s.setNdsErr(err.Error())
			log.Printf("قراءة المتصلين: %v", err)
			continue
		}
		s.setNdsErr("")
		now := time.Now().Unix()
		present := map[string]bool{}
		for mac, c := range clients {
			macU := upperMAC(mac)
			present[macU] = true
			sess, ok := s.store.SessionByMACAny(macU)
			if !ok {
				continue
			}
			s.store.MarkSeen(sess.ID)
			secs := atoiSafe(c.SessionSt)
			if secs > 0 {
				secs = now - secs
			}
			bytes := (atoiSafe(c.Download) + atoiSafe(c.Upload)) * 1024
			// ApplyUsage بيخصم الفرق عن آخر Snapshot محفوظ في الجلسة نفسها،
			// فإعادة تشغيل الخدمة مش بتعيد حساب الجلسة من الأول.
			code, exhausted := s.store.ApplyUsage(sess.ID, secs, bytes, now)
			if exhausted {
				log.Printf("الكارت %s خلص — قطع %s", code, macU)
				if err := s.nds.Deauth(macU); err != nil {
					log.Printf("قطع %s: %v", macU, err)
					continue
				}
				s.store.CloseSession(sess.ID, now)
			}
		}
		for _, sess := range s.store.ActiveSessions() {
			if present[upperMAC(sess.MAC)] {
				continue
			}
			if s.store.MarkMissing(sess.ID, 3) {
				log.Printf("قفل جلسة %s (%s) — مش موجودة في openNDS", sess.Code, sess.MAC)
				s.store.CloseSession(sess.ID, now)
			}
		}
		s.reapDisabled(now)
		if time.Since(lastSave) > 30*time.Second {
			if err := s.store.Save(); err != nil {
				log.Printf("حفظ الاستهلاك: %v", err)
			}
			lastSave = time.Now()
		}
	}
}

func upperMAC(m string) string {
	b := []byte(m)
	for i := 0; i < len(b); i++ {
		if b[i] >= 'a' && b[i] <= 'z' {
			b[i] -= 32
		}
	}
	return string(b)
}

// reapDisabled: أي جلسة كارت اتوقف بنحاول نقطعها مع كل دورة،
// فلو القطع فشل وقت التعطيل مش بيفضل معلّق للأبد.
func (s *Server) reapDisabled(now int64) {
	for _, sess := range s.store.ActiveSessions() {
		c, ok := s.store.Card(sess.Code)
		if !ok || !c.Disabled {
			continue
		}
		if err := s.nds.Deauth(sess.MAC); err != nil {
			log.Printf("قطع %s (كارت متوقف): %v", sess.MAC, err)
			continue
		}
		log.Printf("قطع %s — الكارت %s متوقف", sess.MAC, sess.Code)
		s.store.CloseSession(sess.ID, now)
	}
}
