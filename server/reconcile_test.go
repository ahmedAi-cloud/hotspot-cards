package main

import (
	"fmt"
	"testing"
	"time"
)

// العميل اللي في ndsctl من غير جلسة عندنا لازم يتقطع، واللي ليه جلسة يتحسب عادي.
func TestReconcileDropsOrphanAndChargesSession(t *testing.T) {
	s := testServer(t)
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	if _, err := s.store.LoginCard(codes[0], "AA:BB:CC:00:09:01", "10.0.9.1", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	clients := map[string]ndsClient{
		"AA:BB:CC:00:09:01": {MAC: "AA:BB:CC:00:09:01", SessionSt: "0", Download: "1024", Upload: "0"},
		"AA:BB:CC:00:09:02": {MAC: "AA:BB:CC:00:09:02", SessionSt: "0", Download: "1024", Upload: "0"},
	}
	var deauthed []string
	s.reconcile(clients, now, func(mac string) error {
		deauthed = append(deauthed, mac)
		return nil
	})
	if len(deauthed) != 1 || deauthed[0] != "AA:BB:CC:00:09:02" {
		t.Fatalf("القطع غلط: %v", deauthed)
	}
	c, _ := s.store.Card(codes[0])
	if c.UsedBytes != 1024*1024 {
		t.Fatalf("الاستهلاك مش محسوب: %d", c.UsedBytes)
	}
}

// ضمان المدة: لو openNDS مدّ الوقت (مسار × 60)، إحنا بنقفل عند حد الجلسة الحقيقي
func TestSessionLengthBackstop(t *testing.T) {
	s := testServer(t)
	p, err := s.store.UpsertProfile(Profile{Name: "نص ساعة", DownKbps: 2048, UpKbps: 512, SessionMin: 1, SharedUsers: 1})
	if err != nil {
		t.Fatal(err)
	}
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	sess, err := s.store.LoginCard(codes[0], "AA:BB:CC:00:09:03", "10.0.9.3", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	if sess.LimitSec != 60 {
		t.Fatalf("حد الجلسة مش 60 ثانية: %d", sess.LimitSec)
	}
	now := time.Now().Unix()
	var deauthed []string
	clients := map[string]ndsClient{
		"AA:BB:CC:00:09:03": {MAC: "AA:BB:CC:00:09:03", SessionSt: fmt.Sprint(now - 61), Download: "0", Upload: "0"},
	}
	s.reconcile(clients, now, func(mac string) error {
		deauthed = append(deauthed, mac)
		return nil
	})
	if len(deauthed) != 1 {
		t.Fatalf("مدة الجلسة مش متطبقة: %v", deauthed)
	}
}
