package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// ---------- الملفات ----------

const maxUploadBytes = 256 << 20 // 256 ميجا

var writeBlocked = []string{"/proc", "/sys", "/dev"}

func cleanAbs(p string) (string, error) {
	if p == "" {
		p = "/"
	}
	if !strings.HasPrefix(p, "/") {
		return "", errors.New("المسار لازم يبدأ بـ /")
	}
	p = path.Clean(p)
	if p == "" {
		p = "/"
	}
	return p, nil
}

func writeBlockedPath(p string) bool {
	for _, b := range writeBlocked {
		if p == b || strings.HasPrefix(p, b+"/") {
			return true
		}
	}
	return false
}

func (s *Server) routesFiles(m *http.ServeMux) {
	guard := s.authGuard
	m.HandleFunc("GET /api/files", guard(s.handleFileList))
	m.HandleFunc("GET /api/files/download", guard(s.handleFileDownload))
	m.HandleFunc("POST /api/files/upload", guard(s.handleFileUpload))
	m.HandleFunc("POST /api/files/mkdir", guard(s.handleFileMkdir))
	m.HandleFunc("POST /api/files/rename", guard(s.handleFileRename))
	m.HandleFunc("POST /api/files/delete", guard(s.handleFileDelete))
	m.HandleFunc("POST /api/exec", guard(s.handleExec))
	m.HandleFunc("GET /api/portal", guard(s.handlePortalGet))
	m.HandleFunc("PUT /api/portal", guard(s.handlePortalSave))
	m.HandleFunc("POST /api/portal/reset", guard(s.handlePortalReset))
}

type fileEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Dir   bool   `json:"dir"`
	Size  int64  `json:"size"`
	Mtime int64  `json:"mtime"`
	Mode  string `json:"mode"`
	Link  bool   `json:"link"`
}

func (s *Server) handleFileList(w http.ResponseWriter, r *http.Request) {
	dir, err := cleanAbs(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		writeErr(w, 400, "مش قادر أقرا المجلد: "+err.Error())
		return
	}
	out := make([]fileEntry, 0, len(ents))
	for _, e := range ents {
		info, ierr := e.Info()
		fe := fileEntry{Name: e.Name(), Path: path.Join(dir, e.Name()), Dir: e.IsDir()}
		if ierr == nil {
			fe.Size = info.Size()
			fe.Mtime = info.ModTime().Unix()
			fe.Mode = info.Mode().Perm().String()
			fe.Link = info.Mode()&os.ModeSymlink != 0
			if fe.Link {
				if st, lerr := os.Stat(fe.Path); lerr == nil {
					fe.Dir = st.IsDir()
					fe.Size = st.Size()
				}
			}
		}
		out = append(out, fe)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	parent := path.Dir(dir)
	if dir == "/" {
		parent = ""
	}
	writeJSON(w, 200, map[string]any{"ok": true, "path": dir, "parent": parent, "entries": out})
}

func (s *Server) handleFileDownload(w http.ResponseWriter, r *http.Request) {
	p, err := cleanAbs(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	f, err := os.Open(p)
	if err != nil {
		writeErr(w, 404, "مش قادر أفتح الملف: "+err.Error())
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		writeErr(w, 400, "المسار ده مجلد مش ملف")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+path.Base(p)+"\"")
	http.ServeContent(w, r, path.Base(p), st.ModTime(), f)
}

func (s *Server) handleFileUpload(w http.ResponseWriter, r *http.Request) {
	dir, err := cleanAbs(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if writeBlockedPath(dir) {
		writeErr(w, 400, "ممنوع الكتابة هنا")
		return
	}
	if st, serr := os.Stat(dir); serr != nil || !st.IsDir() {
		writeErr(w, 400, "المجلد مش موجود")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeErr(w, 400, "الملف كبير أو الرفع باظ")
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, 400, "مفيش ملف في الطلب")
		return
	}
	defer file.Close()
	name := filepath.Base(hdr.Filename)
	if name == "." || name == "/" || name == "" {
		writeErr(w, 400, "اسم الملف غلط")
		return
	}
	dst := path.Join(dir, name)
	if writeBlockedPath(dst) {
		writeErr(w, 400, "ممنوع الكتابة هنا")
		return
	}
	tmp := dst + ".part"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		writeErr(w, 400, "مش قادر أكتب: "+err.Error())
		return
	}
	n, cerr := io.Copy(out, file)
	cerr2 := out.Close()
	if cerr != nil || cerr2 != nil {
		_ = os.Remove(tmp)
		writeErr(w, 400, "الرفع قطع في النص")
		return
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		writeErr(w, 400, "مش قادر أحفظ: "+err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "path": dst, "size": n})
}

func (s *Server) handleFileMkdir(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, 400, "بيانات غلط")
		return
	}
	p, err := cleanAbs(req.Path)
	if err != nil || writeBlockedPath(p) {
		writeErr(w, 400, "مسار غلط")
		return
	}
	if err := os.MkdirAll(p, 0o755); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "path": p})
}

func (s *Server) handleFileRename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, 400, "بيانات غلط")
		return
	}
	from, err1 := cleanAbs(req.From)
	to, err2 := cleanAbs(req.To)
	if err1 != nil || err2 != nil || from == "/" || writeBlockedPath(from) || writeBlockedPath(to) {
		writeErr(w, 400, "مسار غلط")
		return
	}
	if err := os.Rename(from, to); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "path": to})
}

func (s *Server) handleFileDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, 400, "بيانات غلط")
		return
	}
	p, err := cleanAbs(req.Path)
	if err != nil || p == "/" || writeBlockedPath(p) {
		writeErr(w, 400, "مسار غلط")
		return
	}
	st, err := os.Lstat(p)
	if err != nil {
		writeErr(w, 404, "مش موجود")
		return
	}
	if st.IsDir() {
		// المجلد لازم يكون فاضي — الحذف بالجملة خطر
		if err := os.Remove(p); err != nil {
			writeErr(w, 400, "المجلد مش فاضي")
			return
		}
	} else if err := os.Remove(p); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// ---------- الطرفية ----------

// limitWriter: بيكتب لحد حد معين وبعد كده بيرمي الباقي (من غير ما يوقف الأمر).
type limitWriter struct {
	buf       bytes.Buffer
	max       int
	truncated bool
}

func (w *limitWriter) Write(p []byte) (int, error) {
	if w.buf.Len() >= w.max {
		w.truncated = true
		return len(p), nil
	}
	room := w.max - w.buf.Len()
	if len(p) > room {
		_, _ = w.buf.Write(p[:room])
		w.truncated = true
		return len(p), nil
	}
	return w.buf.Write(p)
}

const maxExecOut = 256 << 10

func (s *Server) handleExec(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Cmd     string `json:"cmd"`
		Timeout int    `json:"timeout_sec"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, 400, "بيانات غلط")
		return
	}
	if s.store.Settings().ExecDisabled {
		writeErr(w, 403, "الطرفية مقفولة من الإعدادات")
		return
	}
	cmd := strings.TrimSpace(req.Cmd)
	if cmd == "" {
		writeErr(w, 400, "اكتب الأمر الأول")
		return
	}
	if len(cmd) > 4000 {
		writeErr(w, 400, "الأمر طويل أوي")
		return
	}
	secs := req.Timeout
	if secs <= 0 {
		secs = 20
	}
	if secs > 120 {
		secs = 120
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(secs)*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, "/bin/sh", "-c", cmd)
	// كاتب محدود: أمر زي logread -f أو yes بيملأ ذاكرة راوتر 128 ميجا لو جمعناه كله.
	buf := &limitWriter{max: maxExecOut}
	c.Stdout = buf
	c.Stderr = buf
	// مجموعة عمليات مستقلة + قتل المجموعة كلها عند انتهاء الوقت: من غير كده
	// CommandContext بيقتل الـsh بس، والأمر اللي جواه (sleep 30) بيفضل ماسك
	// الأنبوب، وRun() يستنى لحد ما يقفل — فالتايم أوت ما بيحصلش خالص.
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error {
		if c.Process == nil {
			return nil
		}
		if err := syscall.Kill(-c.Process.Pid, syscall.SIGKILL); err != nil {
			return c.Process.Kill()
		}
		return nil
	}
	// شبكة أمان: لو حاجة لسه ماسكة الأنبوب، Wait يرجّع بعد ثانيتين بدل ما يعلّق.
	c.WaitDelay = 2 * time.Second
	err := c.Run()
	out := buf.buf.Bytes()
	truncated := buf.truncated
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		} else {
			code = -1
		}
	}
	msg := ""
	if ctx.Err() == context.DeadlineExceeded {
		msg = fmt.Sprintf("الأمر عدّى %d ثانية واتقطع", secs)
		code = 124
	}
	writeJSON(w, 200, map[string]any{
		"ok": true, "code": code, "output": string(out), "truncated": truncated, "note": msg,
	})
}

// ---------- تصميم البوابة ----------

const maxPortalTpl = 200 << 10

var portalVars = []string{
	"net", "error", "ip", "mac", "tid", "raw", "note", "phone",
	"code", "profile", "usage", "msg", "extra", "rows", "back", "wa",
}

// rowVars: المتغيرات المتاحة جوه {{#rows}}..{{/rows}} في صفحة الأسعار بس —
// كل باقة بتتكرر بيها الشريحة دي. راجع fillRows في portal.go.
var rowVars = []string{"name", "speed", "data", "days", "price"}

func (s *Server) handlePortalGet(w http.ResponseWriter, r *http.Request) {
	st := s.store.Settings()
	sample := Settings{NetName: st.NetName, Phone: st.Phone, Note: st.Note}
	info := fasInfo{ClientIP: "192.168.1.50", ClientMAC: "AA:BB:CC:DD:EE:01"}
	// نسخة افتراضية بنفس التصميم عشان المستخدم يبدأ منها في المحرر
	blank := sample
	prof := Profile{Name: "باقة 10 جيجا", DownKbps: 10240, UpKbps: 4096, DataMB: 10240, ValidityDays: 30, Price: 100}
	card := &Card{Code: "12345678", FirstUsed: time.Now().Unix() - 5*86400, UsedBytes: 3 << 30}
	sess := &Session{Code: card.Code, LimitSec: 0, LastSec: 0, LastBytes: card.UsedBytes}
	writeJSON(w, 200, map[string]any{
		"ok": true, "login": st.PortalLogin, "status": st.PortalStatus, "prices": st.PortalPrices,
		"defaults": map[string]string{
			"login":  s.portalLogin(blank, info, "tid-sample", ""),
			"status": s.portalStatus(blank, info, sess, card, &prof, "الكارت شغال", toneOK, ""),
			"prices": pricesStarterTemplate(),
		},
		"vars":    portalVars,
		"rowVars": rowVars,
	})
}

func (s *Server) handlePortalSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Login  string `json:"login"`
		Status string `json:"status"`
		Prices string `json:"prices"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, 400, "بيانات غلط")
		return
	}
	if len(req.Login) > maxPortalTpl || len(req.Status) > maxPortalTpl || len(req.Prices) > maxPortalTpl {
		writeErr(w, 400, "التصميم كبير أوي (الحد 200 كيلو)")
		return
	}
	if strings.TrimSpace(req.Login) != "" && !loginTemplateOK(req.Login) {
		writeErr(w, 400, `تصميم صفحة الدخول لازم يكون فيه <form action="/login"> وحقل اسمه name="code" وإلا الدخول هيقف`)
		return
	}
	st := s.store.Settings()
	st.PortalLogin = strings.TrimSpace(req.Login)
	st.PortalStatus = strings.TrimSpace(req.Status)
	st.PortalPrices = strings.TrimSpace(req.Prices)
	if err := s.store.SetSettings(st); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handlePortalReset(w http.ResponseWriter, r *http.Request) {
	st := s.store.Settings()
	st.PortalLogin, st.PortalStatus, st.PortalPrices = "", "", ""
	if err := s.store.SetSettings(st); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
