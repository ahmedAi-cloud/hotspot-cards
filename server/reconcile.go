package main

import "log"

// reconnectKeepSec: قد إيه بنسيب جلسة جهاز خرج (عشان يرجع على صفحة المتبقي)
// مفتوحة قبل ما نعتبرها انتهت. أطول من أي WiFi toggle بكتير.
const reconnectKeepSec = 1800

// reconcile: دورة واحدة من المطابقة بين اللي openNDS شايفه واللي إحنا عارفينه.
// deauth بتتبعت كدالة عشان الاختبار يقدر يشوف القطع من غير راوتر.
func (s *Server) reconcile(clients map[string]ndsClient, now int64, deauth func(string) error) {
	present := map[string]bool{}
	for mac, c := range clients {
		macU := upperMAC(mac)
		present[macU] = true
		sess, ok := s.store.SessionByMACAny(macU)
		if !ok {
			// عميل موثّق فعليًا (state=Authenticated) في openNDS من غير جلسة عندنا:
			// توثيق من بره صفحتنا. لو سبناه بيدخل من غير ما نعدّ استهلاكه، يعني
			// إنترنت مجاني بكارت واحد. أما "Preauthenticated"/غيرها فده مستخدم
			// لسه واقف في صفحة الدخول من غير ما يسجّل كارت — ده طبيعي، مش يتيم،
			// وopenNDS نفسه بيمنعه من الإنترنت لحد ما يسجّل.
			if c.State == "Authenticated" {
				s.dropOrphan(macU, now, deauth)
			}
			continue
		}
		s.store.MarkSeen(sess.ID, ndsConnected(c))
		secs := atoiSafe(c.SessionSt)
		if secs > 0 {
			secs = now - secs
		}
		bytes := (atoiSafe(c.Download) + atoiSafe(c.Upload)) * 1024
		// ApplyUsage بيخصم الفرق عن آخر Snapshot محفوظ في الجلسة نفسها،
		// فإعادة تشغيل الخدمة مش بتعيد حساب الجلسة من الأول.
		code, exhausted := s.store.ApplyUsage(sess.ID, secs, bytes, now)
		// إحنا المرجع في مدة الجلسة: بنقيس من ساعتنا من لحظة إنشاء الجلسة،
		// مش من openNDS. لو openNDS فاهم القيمة دقايق (فبيطول الجلسة 60 مرة)
		// إحنا بنقطع في حد الكارت الحقيقي.
		if sess.LimitSec > 0 && sess.Start > 0 && now-sess.Start >= sess.LimitSec {
			exhausted = true
		}
		if exhausted {
			log.Printf("الكارت %s خلص — قطع %s", code, macU)
			if err := deauth(macU); err != nil {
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
		// إحنا اللي قفلناه في openNDS عشان يرجع يمر على صفحة المتبقي (ميزة
		// -reconnect): بنسيب جلسة الكارت مفتوحة بالرصيد اللي فاضل، عشان لما
		// يرجع يشوف المتبقي بدل ما يكتب الكود تاني. لو مارجعش خلال النص
		// ساعة، بيرجع للحكم العادي (الجلسة بتتقفل).
		if sess.ReconnectAt > 0 && now-sess.ReconnectAt < reconnectKeepSec {
			continue
		}
		if s.store.MarkMissing(sess.ID, 3) {
			log.Printf("قفل جلسة %s (%s) — مش موجودة في openNDS", sess.Code, sess.MAC)
			s.store.CloseSession(sess.ID, now)
		}
	}
}

// dropOrphan: بيقطع عميل موثّق في openNDS من غير جلسة. بنسجل مرة كل 10 دقايق
// للمشترك نفسه عشان اللوج ميتغرقش لو القطع فشل.
func (s *Server) dropOrphan(mac string, now int64, deauth func(string) error) {
	s.orphanMu.Lock()
	if s.orphanLog == nil {
		s.orphanLog = map[string]int64{}
	}
	if now-s.orphanLog[mac] > 600 {
		s.orphanLog[mac] = now
		log.Printf("جهاز %s متوصل من غير جلسة كارت — بنقطعه", mac)
	}
	s.orphanMu.Unlock()
	if err := deauth(mac); err != nil {
		log.Printf("قطع اليتيم %s: %v", mac, err)
	}
}
