package main

import (
	"bufio"
	"context"
	"log"
	"os/exec"
	"strings"
	"time"
)

var (
	// قبل ما نقرر إن الجهاز خرج فعلًا: بنستنى شوية ونتأكد إنه لسه بره.
	// (متغيرات مش ثوابت عشان الاختبارات ماتستناش.)
	reconnectConfirmDelay = 2 * time.Second
	// أقل مدة بين «خرج» و«رجع» نعتبرها reconnect حقيقي. التنقّل بين 2.4 و5
	// جيجا بيدّي حذف وإضافة في أقل من ثانية، ومش عايزين نقطع جهاز متصل.
	reconnectRoamGuard = 700 * time.Millisecond
	// تأخير المحاولة التانية للقطع لما openNDS لسه ماعندهوش العميل
	reconnectRetryDelay = 1500 * time.Millisecond
)

const (
	// الجهاز اللي مش بيفتح متصفح (تلفزيون، كاميرا) بنأكده إحنا بعد المدة دي
	// بدل ما يفضل من غير إنترنت.
	reconnectSilentAfter = 25 * time.Second
	// بعد كده بننسى الموضوع خالص
	reconnectForget = 5 * time.Minute
	// أقل مدة بين قطعتين لنفس الجهاز (ماتحصلش قطعتين على نفس الحدث)
	reconnectCutCooldown = 30
)

// reconnectLoop: بيراقب جدول الـMAC بتاع البريج. أي جهاز بيسيب الشبكة بيظهر
// «Deleted» — بنشوف هل له جلسة كارت شغالة، ولو خرج فعلًا بنقفله في openNDS
// عشان لما يرجع يمر على صفحة المتبقي (وجلسة الكارت بتفضل مفتوحة بالرصيد).
func (s *Server) reconnectLoop(fdbCmd string) {
	for {
		s.watchFDB(fdbCmd)
		time.Sleep(5 * time.Second)
	}
}

func (s *Server) watchFDB(cmdline string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", cmdline)
	out, err := cmd.StdoutPipe()
	if err != nil {
		log.Printf("مراقبة خروج الأجهزة: %v", err)
		return
	}
	if err := cmd.Start(); err != nil {
		log.Printf("مراقبة خروج الأجهزة مش شغالة (%s): %v", cmdline, err)
		return
	}
	log.Printf("مراقبة خروج الأجهزة شغالة (%s)", cmdline)
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 2 {
			continue
		}
		mac := strings.ToUpper(f[1])
		switch {
		case strings.EqualFold(f[0], "Deleted"):
			go s.departed(mac)
		case strings.EqualFold(f[0], "Added"):
			// أهم حدث في الميزة: التليفون بيرجع بعد قفل/فتح الواي فاي. لو
			// استنينا نتأكد إنه «مش موجود» الأول، بيرجع قبل ما نتأكد.
			go s.returned(mac)
		}
	}
	_ = cmd.Wait()
	log.Printf("مراقبة خروج الأجهزة وقفت — بحاول تاني")
}

// noteAbsent / takeAbsent: بنسجل وقت خروج الجهاز عشان نعرف لما يرجع إن ده
// كان قفل/فتح حقيقي مش تنقّل بين ترددين.
func (s *Server) noteAbsent(mac string, nowMs int64) {
	s.absentMu.Lock()
	if s.absent == nil {
		s.absent = map[string]int64{}
	}
	if len(s.absent) > 256 {
		s.absent = map[string]int64{}
	}
	s.absent[mac] = nowMs
	s.absentMu.Unlock()
}

func (s *Server) takeAbsent(mac string) (int64, bool) {
	s.absentMu.Lock()
	defer s.absentMu.Unlock()
	t, ok := s.absent[mac]
	if ok {
		delete(s.absent, mac)
	}
	return t, ok
}

// departed: جهاز طلع من جدول البريج. بنسجّل خروجه، وبعد لحظة بنتأكد إنه لسه
// بره قبل ما نعمل أي حاجة (لو رجع بسرعة، returned هي اللي هتتعامل معاه).
func (s *Server) departed(mac string) {
	if mac == "" {
		return
	}
	if _, ok := s.store.ActiveSessionByMAC(mac); !ok {
		return
	}
	s.noteAbsent(mac, time.Now().UnixMilli())
	time.Sleep(reconnectConfirmDelay)
	if s.present != nil {
		if here, err := s.present(mac); err == nil && here {
			return // رجع بسرعة: returned() هو المسؤول
		}
	}
	s.cutForPortal(mac, "خرج")
}

// returned: جهاز رجع للشبكة بعد ما كان خرج. لو خروجه كان حقيقي (أكتر من
// reconnectRoamGuard) بنقفل جلسته القديمة في openNDS في اللحظة دي، فأول طلب
// بيروح للبوابة وصفحة المتبقي تظهر لوحدها. جلسة الكارت بتفضل مفتوحة بالرصيد.
func (s *Server) returned(mac string) {
	if mac == "" {
		return
	}
	t, ok := s.takeAbsent(mac)
	if !ok {
		return // أول ما يدخل الشبكة: مفيش خروج قبله
	}
	if time.Since(time.UnixMilli(t)) < reconnectRoamGuard {
		return // تنقّل سريع بين ترددين، مش قفل وفتح
	}
	if _, ok := s.store.ActiveSessionByMAC(mac); !ok {
		return
	}
	s.cutForPortal(mac, "رجع")
}

// cutForPortal: بنقفل جلسة الجهاز في openNDS (هو لسه موثّق من قبل القفل/الفتح)
// عشان أول طلب بتاعه يعدي على البوابة. مابنلمسش جلسة الكارت.
func (s *Server) cutForPortal(mac, why string) {
	sess, ok := s.store.ActiveSessionByMAC(mac)
	if !ok {
		return
	}
	now := time.Now().Unix()
	s.pendingMu.Lock()
	if t, ok := s.pending[mac]; ok && now-t < reconnectCutCooldown {
		s.pendingMu.Unlock()
		return // اتقطع قريب، مفيش داعي تاني
	}
	s.pendingMu.Unlock()
	if err := s.nds.Deauth(mac); err != nil {
		// openNDS ممكن لسه ماعندهوش العميل في اللحظة دي (لسه بيسجّل نفسه
		// بعد ما رجع): بنستنى ونحاول مرة واحدة كمان.
		time.Sleep(reconnectRetryDelay)
		if err2 := s.nds.Deauth(mac); err2 != nil {
			log.Printf("قطع %s (%s): %v", mac, why, err2)
			return
		}
	}
	now = time.Now().Unix()
	s.store.SetReconnect(sess.ID, now)
	s.pendingMu.Lock()
	if s.pending == nil {
		s.pending = map[string]int64{}
	}
	s.pending[mac] = now
	s.pendingMu.Unlock()
	log.Printf("%s %s — قفلت جلسته في openNDS عشان يرجع على صفحة المتبقي (كارت %s)", why, mac, sess.Code)
}

// reauthPending: بيتنادى من دورة الـpoll. الجهاز اللي رجع ومرّ على صفحة
// المتبقي بيتأكد من صفحتنا (openNDS بيبقى عارفه Authenticated) فبنشيله من
// القائمة. اللي مارجعش يفتح متصفح (تلفزيون/كاميرا) بنأكده إحنا بعد
// reconnectSilentAfter عشان مايفضلش من غير إنترنت.
func (s *Server) reauthPending(now int64, clients map[string]ndsClient) {
	byMAC := make(map[string]ndsClient, len(clients))
	for mac, c := range clients {
		byMAC[upperMAC(mac)] = c
	}
	type todo struct {
		mac  string
		cut  int64
		sess *Session
		lim  reauth
	}
	var due []todo
	s.pendingMu.Lock()
	for mac, seen := range s.portalSeen {
		if now-seen > int64(reconnectForget.Seconds()) {
			delete(s.portalSeen, mac)
		}
	}
	for mac, t := range s.pending {
		if now-t > int64(reconnectForget.Seconds()) {
			delete(s.pending, mac)
			continue
		}
		sess, ok := s.store.ActiveSessionByMAC(mac)
		if !ok {
			delete(s.pending, mac)
			continue
		}
		c, inList := byMAC[mac]
		if !inList {
			continue // لسه بره الشبكة
		}
		if strings.EqualFold(c.State, "Authenticated") {
			delete(s.pending, mac) // رجع واتأكد من صفحة المتبقي
			continue
		}
		if now-t < int64(reconnectSilentAfter.Seconds()) {
			continue // لسه في وقت إنه يفتح صفحة المتبقي بنفسه
		}
		if seen, ok := s.portalSeen[mac]; ok && seen >= t {
			// فتح صفحة المتبقي بنفسه: هو اللي هيضغط «كمل». التأكيد من وراه
			// كان بيخلّي التليفون يقفل الصفحة وهو بيقرا رصيده.
			continue
		}
		lim, live := s.reauthLimits(sess, sess.Code)
		if !live {
			delete(s.pending, mac) // الكارت خلص: مفيش إعادة تأكيد
			continue
		}
		due = append(due, todo{mac, t, sess, lim})
	}
	s.pendingMu.Unlock()

	// النداء على openNDS بره القفل: بياخد ثواني، وفتح صفحة البوابة محتاج نفس القفل
	for _, d := range due {
		s.pendingMu.Lock()
		seen := s.portalSeen[d.mac] >= d.cut // فتح الصفحة واحنا مستنيين دورنا
		s.pendingMu.Unlock()
		if seen {
			continue
		}
		if err := s.nds.Auth(d.sess.MAC, d.lim.sessionMin(), d.sess.RateUp, d.sess.RateDown,
			d.lim.upKB, d.lim.dnKB, d.lim.custom); err != nil {
			log.Printf("إعادة تأكيد %s (من غير متصفح): %v", d.mac, err)
			continue
		}
		s.store.ClearReconnect(d.sess.ID)
		s.pendingMu.Lock()
		delete(s.pending, d.mac)
		s.pendingMu.Unlock()
		log.Printf("رجعت %s من غير متصفح — أكدتها بالباقي (كارت %s)", d.mac, d.sess.Code)
	}
}

// macOnBridge: هل الـMAC لسه في جدول البريج (يعني لسه متصل بالواي فاي)؟
// fdb بس: جدول الجيران بيسيب أثر للجهاز اللي خرج دقايق، فالاعتماد عليه كان
// هيخلي الميزة مش شغالة.
func macOnBridge(mac string) (bool, error) {
	if mac == "" {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "bridge", "fdb", "show").CombinedOutput()
	if err != nil {
		return false, err
	}
	return strings.Contains(strings.ToUpper(string(out)), strings.ToUpper(mac)), nil
}

// fdbMACs: كل الـMACs الموجودة في جدول البريج دلوقتي (حروف كبيرة).
func fdbMACs() (map[string]bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "bridge", "fdb", "show").CombinedOutput()
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || !strings.Contains(f[1], ":") {
			continue
		}
		set[strings.ToUpper(f[0])] = true
	}
	return set, nil
}

// diffFDB: اللي خرج واللي رجع بين قراءتين.
func diffFDB(prev, cur map[string]bool) (gone, back []string) {
	for mac := range prev {
		if !cur[mac] {
			gone = append(gone, mac)
		}
	}
	for mac := range cur {
		if !prev[mac] {
			back = append(back, mac)
		}
	}
	return gone, back
}

// pollFDB: شبكة أمان لو `bridge monitor` مابعتش أحداث (نسخة bridge مختلفة أو
// العملية وقفت). بيقرا الجدول كل pollFDBEvery ويولّد نفس أحداث خرج/رجع، ونفس
// الحمايات بتمنع أي قطع مكرر.
func (s *Server) pollFDB(every time.Duration) {
	prev, err := fdbMACs()
	if err != nil {
		prev = map[string]bool{}
	}
	for {
		time.Sleep(every)
		cur, err := fdbMACs()
		if err != nil {
			continue
		}
		gone, back := diffFDB(prev, cur)
		for _, mac := range gone {
			go s.departed(mac)
		}
		for _, mac := range back {
			go s.returned(mac)
		}
		prev = cur
	}
}
