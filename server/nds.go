package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

type NDS struct {
	Path string
	// Dump: آخر قايمة عملاء بتتكتب هنا، عشان سكربت السرعات يقراها بدل ما ينادي
	// ndsctl بنفسه ويزاحمنا. فاضي = مابنكتبش.
	Dump string

	mu       sync.Mutex // نداء ndsctl واحد مننا في المرة
	cached   map[string]ndsClient
	cachedAt time.Time // وقت بداية آخر قراءة نجحت

	stuckMu    sync.Mutex
	stuckSince time.Time // من إمتى فيه اتصال واقف في طابور openNDS وهو نايم
}

type ndsClient struct {
	MAC        string `json:"mac"`
	IP         string `json:"ip"`
	Token      string `json:"token"`
	State      string `json:"state"`
	SessionEnd string `json:"session_end"`
	SessionSt  string `json:"session_start"`
	Download   string `json:"download_this_session"`
	Upload     string `json:"upload_this_session"`
	Custom     string `json:"custom"`
}

type ndsList struct {
	Length  string               `json:"client_list_length"`
	Clients map[string]ndsClient `json:"clients"`
}

// ndsctl بيخدم طلب واحد في نفس اللحظة: لو حد تاني (عيّنة السرعة كل ثانية،
// الـpoll، سكربت limits) بيكلمه في نفس اللحظة بيرجع exit 4 و«ndsctl thread is
// busy». الرد ده مش فشل حقيقي — بنعيد بعد لحظة بدل ما نسيب قطع/تأكيد عميل
// يضيع (قطع الجهاز اللي خرج في -reconnect كان بيفشل بالسبب ده على راوتر حقيقي).
var (
	ndsBusyTries = 8
	ndsBusyWait  = 250 * time.Millisecond
)

func ndsBusy(out string) bool {
	return strings.Contains(strings.ToLower(out), "busy")
}

func (n *NDS) run(args ...string) (string, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.runLocked(args...)
}

func (n *NDS) runLocked(args ...string) (string, error) {
	var (
		out string
		err error
	)
	for i := 0; i < ndsBusyTries; i++ {
		out, err = n.runOnce(args...)
		if err == nil || !ndsBusy(out) {
			return out, err
		}
		n.checkStuck()
		time.Sleep(ndsBusyWait * time.Duration(i+1))
	}
	return out, err
}

// ndsTimeout: openNDS بينام شوية مع كل عميل وهو بيجهّز json، فالرد بيطول مع
// عددهم (11 جهاز = 8 ثواني). المهلة كانت 8 ثواني، وقتل ndsctl وهو مستني بيسيب
// اتصاله في طابور openNDS وبيوقف ndsctl خالص، فالمهلة لازم تبقى بعيدة عن الرد.
const ndsTimeout = 90 * time.Second

func (n *NDS) runOnce(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), ndsTimeout)
	defer cancel()
	done := make(chan struct{})
	defer close(done)
	go func() {
		t := time.NewTicker(3 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				n.checkStuck()
			}
		}
	}()
	cmd := exec.CommandContext(ctx, n.Path, args...)
	out, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return "", errors.New("ndsctl ماردش")
	}
	if err != nil {
		return string(out), fmt.Errorf("ndsctl %s: %v (%s)", args[0], err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// Auth authenticates a client. sessionMin 0 = unlimited, rates in kbps, quotas in kB.
// ndsctl بتاع openNDS بيتطابق مع الـMAC بحروف صغيرة بس جوه جدول عملائه — لو
// بعتناله الـMAC بحروف كبيرة (زي ما بنخزنه إحنا في الداتابيز) بيرجع
// "Client ... not found" حتى لو العميل متصل فعلاً. فبنحول لحروف صغيرة هنا بس،
// مكان واحد، قبل أي نداء فعلي لـndsctl auth/deauth.
func (n *NDS) Auth(mac string, sessionMin, upKbps, downKbps int, upQuotaKB, downQuotaKB int64, custom string) error {
	_, err := n.run("auth", strings.ToLower(mac),
		strconv.Itoa(sessionMin),
		strconv.Itoa(upKbps),
		strconv.Itoa(downKbps),
		strconv.FormatInt(upQuotaKB, 10),
		strconv.FormatInt(downQuotaKB, 10),
		custom,
	)
	return err
}

func (n *NDS) Deauth(mac string) error {
	_, err := n.run("deauth", strings.ToLower(mac))
	return err
}

// ndsConnected: الجهاز موثّق فعلاً وعنده نت. openNDS بيعرض في نفس القايمة
// الأجهزة اللي لسه واقفة على البوابة (Preauthenticated)، ودي مش متصلة.
func ndsConnected(c ndsClient) bool {
	return !strings.EqualFold(c.State, "Preauthenticated")
}

// Clients: لو نداءين اتزاحموا، التاني بياخد نتيجة الأول لو بدأت بعد ما هو طلب،
// بدل ما openNDS يجهّز نفس القايمة مرتين.
func (n *NDS) Clients() (map[string]ndsClient, error) {
	asked := time.Now()
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.cached != nil && n.cachedAt.After(asked) {
		return n.cached, nil
	}
	started := time.Now()
	out, err := n.runLocked("json")
	if err != nil {
		return nil, err
	}
	start := strings.Index(out, "{")
	if start < 0 {
		return nil, errors.New("مفيش رد من ndsctl")
	}
	var l ndsList
	if err := json.Unmarshal([]byte(out[start:]), &l); err != nil {
		return nil, fmt.Errorf("رد ndsctl مش مفهوم: %v", err)
	}
	if l.Clients == nil {
		l.Clients = map[string]ndsClient{}
	}
	n.cached, n.cachedAt = l.Clients, started
	if n.Dump != "" {
		tmp := n.Dump + ".tmp"
		if werr := os.WriteFile(tmp, []byte(out[start:]), 0o600); werr == nil {
			werr = os.Rename(tmp, n.Dump)
			if werr != nil {
				log.Printf("قايمة العملاء للسرعات: %v", werr)
			}
		}
	}
	return l.Clients, nil
}

// Healthy: هل openNDS رد من قريب؟ شاشة الإدارة بتسأل كتير، فمابنعملش نداء جديد
// طول ما آخر رد لسه حديث.
func (n *NDS) Healthy() error {
	if n.mu.TryLock() {
		fresh := n.cached != nil && time.Since(n.cachedAt) < time.Minute
		n.mu.Unlock()
		if fresh {
			return nil
		}
	}
	_, err := n.Clients()
	return err
}

// ndsStuckAfter: الاتصال لازم يفضل واقف المدة دي وopenNDS نايم قبل ما نفكّه.
var ndsStuckAfter = 9 * time.Second

// checkStuck: openNDS 10.3.1 بيقبل اتصال واحد مع كل إشارة (epoll ET)، فلو
// اتصالين وصلوا مع بعض التاني بيفضل في الطابور، وقفل ndsctl بيمنع أي اتصال جديد
// يصحّيه: ndsctl بيقف خالص والعدادات بتثبت. بنسحب الاتصال الواقف ونقفله، من غير
// ما نلمس openNDS أو العملاء.
func (n *NDS) checkStuck() {
	n.stuckMu.Lock()
	defer n.stuckMu.Unlock()
	if !ndsQueueStuck(false) {
		n.stuckSince = time.Time{}
		return
	}
	if n.stuckSince.IsZero() {
		n.stuckSince = time.Now()
		return
	}
	if time.Since(n.stuckSince) < ndsStuckAfter {
		return
	}
	n.stuckSince = time.Time{}
	if ndsQueueStuck(true) {
		log.Printf("ndsctl كان واقف في openNDS — فكّيت الاتصال العالق، ومفيش عميل اتقطع")
	}
}

func atoiSafe(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "null" {
		return 0
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		f, err2 := strconv.ParseFloat(s, 64)
		if err2 != nil {
			return 0
		}
		return int64(f)
	}
	return v
}
