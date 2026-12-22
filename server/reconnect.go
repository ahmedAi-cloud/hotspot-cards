package main

import (
	"bufio"
	"context"
	"log"
	"os/exec"
	"strings"
	"time"
)

const (
	// قبل ما نقرر إن الجهاز خرج فعلًا: التنقّل بين 2.4 و5 جيجا بيدّي حذف
	// وإضافة في أقل من ثانية، ومش عايزين نقطع جهاز متصل.
	reconnectConfirmDelay = 2 * time.Second
	// الجهاز اللي مش بيفتح متصفح (تلفزيون، كاميرا) بنأكده إحنا بعد المدة دي
	// بدل ما يفضل من غير إنترنت.
	reconnectSilentAfter = 25 * time.Second
	// بعد كده بننسى الموضوع خالص
	reconnectForget = 5 * time.Minute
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
		if len(f) < 2 || !strings.EqualFold(f[0], "Deleted") {
			continue
		}
		go s.departed(strings.ToUpper(f[1]))
	}
	_ = cmd.Wait()
	log.Printf("مراقبة خروج الأجهزة وقفت — بحاول تاني")
}

// departed: جهاز ساب الشبكة. بنستنى لحظة ونتأكد إنه مارجعش، وبعدها بنقفله
// في openNDS (هو أصلاً بره) عشان لما يرجع يعدّي على صفحة المتبقي.
func (s *Server) departed(mac string) {
	if mac == "" {
		return
	}
	sess, ok := s.store.ActiveSessionByMAC(mac)
	if !ok {
		return
	}
	time.Sleep(reconnectConfirmDelay)
	if s.present != nil {
		if here, err := s.present(mac); err == nil && here {
			return // رجع بسرعة (أو تنقّل بين ترددين) — مفيش قطع
		}
	}
	if err := s.nds.Deauth(mac); err != nil {
		log.Printf("قطع %s بعد خروجه: %v", mac, err)
		return
	}
	now := time.Now().Unix()
	s.store.SetReconnect(sess.ID, now)
	s.pendingMu.Lock()
	if s.pending == nil {
		s.pending = map[string]int64{}
	}
	s.pending[mac] = now
	s.pendingMu.Unlock()
	log.Printf("خرج %s — قفلت جلسته في openNDS عشان يرجع على صفحة المتبقي (كارت %s)", mac, sess.Code)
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
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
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
		lim, live := s.reauthLimits(sess, sess.Code)
		if !live {
			delete(s.pending, mac) // الكارت خلص: مفيش إعادة تأكيد
			continue
		}
		if err := s.nds.Auth(sess.MAC, lim.sessionMin(), sess.RateUp, sess.RateDown,
			lim.upKB, lim.dnKB, lim.custom); err != nil {
			log.Printf("إعادة تأكيد %s (من غير متصفح): %v", mac, err)
			continue
		}
		delete(s.pending, mac)
		log.Printf("رجعت %s من غير متصفح — أكدتها بالباقي (كارت %s)", mac, sess.Code)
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
