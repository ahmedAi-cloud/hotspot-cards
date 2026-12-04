package main

import (
	"log"
	"time"
)

type seenState struct {
	secs  int64
	bytes int64
}

func (s *Server) pollLoop(every time.Duration) {
	if every < 5*time.Second {
		every = 5 * time.Second
	}
	seen := map[string]seenState{}
	lastSave := time.Now()
	for {
		time.Sleep(every)
		clients, err := s.nds.Clients()
		if err != nil {
			s.ndsErr = err.Error()
			log.Printf("قراءة المتصلين: %v", err)
			continue
		}
		s.ndsErr = ""
		now := time.Now().Unix()
		present := map[string]bool{}
		for mac, c := range clients {
			macU := upperMAC(mac)
			present[macU] = true
			sess, ok := s.store.SessionByMACAny(macU)
			if !ok {
				continue
			}
			secs := atoiSafe(c.SessionSt)
			if secs > 0 {
				secs = now - secs
			}
			bytes := (atoiSafe(c.Download) + atoiSafe(c.Upload)) * 1024
			prev := seen[sess.ID]
			dSec := secs - prev.secs
			dBytes := bytes - prev.bytes
			if dSec < 0 || dBytes < 0 {
				dSec, dBytes = 0, 0
			}
			seen[sess.ID] = seenState{secs: secs, bytes: bytes}
			code, exhausted := s.store.ApplyUsage(sess.ID, dSec, dBytes, now)
			if exhausted {
				log.Printf("الكارت %s خلص — قطع %s", code, macU)
				if err := s.nds.Deauth(macU); err != nil {
					log.Printf("قطع %s: %v", macU, err)
				}
				s.store.CloseSession(sess.ID, now)
				delete(seen, sess.ID)
			}
		}
		for _, sess := range s.store.ActiveSessions() {
			if !present[upperMAC(sess.MAC)] {
				s.store.CloseSession(sess.ID, now)
				delete(seen, sess.ID)
			}
		}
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
