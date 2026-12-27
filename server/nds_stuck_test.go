package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// نداءات متزاحمة على القايمة: openNDS بيجهّزها مرة أو اتنين، مش مرة لكل واحد.
// والقايمة بتتكتب لسكربت السرعات.
func TestClientsSharedAndDumped(t *testing.T) {
	dir := t.TempDir()
	count, stub := filepath.Join(dir, "n"), filepath.Join(dir, "ndsctl")
	js := `{"client_list_length":"1","clients":{"aa:bb:cc:00:15:01":{"mac":"aa:bb:cc:00:15:01","state":"Authenticated"}}}`
	if err := os.WriteFile(stub, []byte("#!/bin/sh\necho x >> "+count+"\nsleep 0.4\necho '"+js+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	n := &NDS{Path: stub, Dump: filepath.Join(dir, "clients.json")}
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if c, err := n.Clients(); err != nil || len(c) != 1 {
				t.Errorf("القايمة: %v %v", c, err)
			}
		}()
	}
	wg.Wait()
	b, _ := os.ReadFile(count)
	if calls := strings.Count(string(b), "x"); calls > 2 {
		t.Fatalf("6 نداءات متزاحمة عملوا %d ndsctl", calls)
	}
	if d, _ := os.ReadFile(n.Dump); strings.TrimSpace(string(d)) != js {
		t.Fatalf("القايمة ماتكتبتش: %q", d)
	}
	before := strings.Count(string(b), "x")
	if err := n.Healthy(); err != nil {
		t.Fatal(err)
	}
	if b, _ = os.ReadFile(count); strings.Count(string(b), "x") != before {
		t.Fatal("Healthy عمل نداء جديد والرد لسه حديث")
	}
}

// رد أبطأ من المهلة القديمة (8 ثواني) مايتقتلش.
func TestSlowAnswerIsNotKilled(t *testing.T) {
	if ndsTimeout < 60*time.Second {
		t.Fatalf("المهلة قصيرة: %v", ndsTimeout)
	}
}
