package main

import (
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// ---------- صحة الراوتر ----------

func readFirst(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func memInfo() (totalKB, availKB int64) {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		v, _ := strconv.ParseInt(f[1], 10, 64)
		switch f[0] {
		case "MemTotal:":
			totalKB = v
		case "MemAvailable:":
			availKB = v
		}
	}
	return
}

func serviceState(name string) string {
	if _, err := os.Stat("/etc/init.d/" + name); err != nil {
		return "مش متسطب"
	}
	out, _ := exec.Command("/etc/init.d/"+name, "running").CombinedOutput()
	if strings.Contains(string(out), "running") {
		return "شغال"
	}
	return "واقف"
}

func (s *Server) handleSystem(w http.ResponseWriter, r *http.Request) {
	total, avail := memInfo()
	upSec := int64(0)
	if f := strings.Fields(readFirst("/proc/uptime")); len(f) > 0 {
		if v, err := strconv.ParseFloat(f[0], 64); err == nil {
			upSec = int64(v)
		}
	}
	temp := ""
	if b, err := os.ReadFile("/sys/class/thermal/thermal_zone0/temp"); err == nil {
		if v, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
			temp = strconv.FormatFloat(float64(v)/1000, 'f', 1, 64)
		}
	}
	var diskFree, diskTotal int64
	var st syscall.Statfs_t
	if err := syscall.Statfs("/", &st); err == nil {
		diskTotal = int64(st.Blocks) * int64(st.Bsize)
		diskFree = int64(st.Bavail) * int64(st.Bsize)
	}
	writeJSON(w, 200, map[string]any{
		"ok": true, "version": s.version, "go": runtime.Version(),
		"uptime_sec": upSec, "load": readFirst("/proc/loadavg"), "temp_c": temp,
		"mem_total_kb": total, "mem_avail_kb": avail,
		"disk_total": diskTotal, "disk_free": diskFree,
		"services": map[string]string{
			"opennds":  serviceState("opennds"),
			"dnsmasq":  serviceState("dnsmasq"),
			"hotspotd": serviceState("hotspotd"),
		},
		"now": time.Now().Unix(),
	})
}

// ---------- تعطيل الكروت المنتهية ----------

func (s *Server) handleDisableExpired(w http.ResponseWriter, r *http.Request) {
	views, _ := s.store.Cards(CardFilter{Limit: 100000})
	n := 0
	for _, v := range views {
		if v.Status != "expired" || v.Disabled {
			continue
		}
		if err := s.store.SetCardDisabled(v.Code, true); err == nil {
			n++
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true, "disabled": n})
}

// ---------- استرجاع نسخة احتياطية ----------

func (s *Server) handleRestore(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Profiles []Profile `json:"profiles"`
		Cards    []Card    `json:"cards"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, 400, "ملف النسخة الاحتياطية غلط")
		return
	}
	profAdd, profSkip := 0, 0
	known := map[string]bool{}
	for _, p := range s.store.Profiles() {
		known[p.ID] = true
	}
	for _, p := range req.Profiles {
		if p.ID == "" || known[p.ID] {
			profSkip++
			continue
		}
		if _, err := s.store.UpsertProfile(p); err == nil {
			profAdd++
			known[p.ID] = true
		} else {
			profSkip++
		}
	}
	added, updated, skipped := 0, 0, 0
	byProfile := map[string][]string{}
	for _, c := range req.Cards {
		if !known[c.ProfileID] || c.Code == "" {
			skipped++
			continue
		}
		byProfile[c.ProfileID] = append(byProfile[c.ProfileID], c.Code)
	}
	for pid, codes := range byProfile {
		a, u, sk, err := s.store.ImportCards(pid, codes, "استرجاع")
		if err != nil {
			skipped += len(codes)
			continue
		}
		added += len(a)
		updated += len(u)
		skipped += len(sk)
	}
	writeJSON(w, 200, map[string]any{
		"ok": true, "profiles_added": profAdd, "profiles_skipped": profSkip,
		"cards_added": added, "cards_updated": updated, "cards_skipped": skipped,
	})
}
