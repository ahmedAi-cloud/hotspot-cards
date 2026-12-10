package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// الاستيراد لازم يضيف ويكمّل، وعمره ما يمسح اللي موجود.
func TestImportMergesAndNeverReplaces(t *testing.T) {
	st, err := NewStore(filepath.Join(t.TempDir(), "cards.db.json"))
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	pid := st.db.Profiles[0].ID
	pid2 := st.db.Profiles[1].ID

	if _, _, _, err := st.ImportCards(pid, []string{"11111111", "22222222", "33333333"}, "قديم"); err != nil {
		t.Fatalf("import قديم: %v", err)
	}
	added, updated, skipped, err := st.ImportCards(pid2, []string{"44444444", "11111111"}, "جديد")
	if err != nil {
		t.Fatalf("import جديد: %v", err)
	}
	if len(added) != 1 || added[0] != "44444444" {
		t.Fatalf("added = %v", added)
	}
	if len(updated) != 1 || updated[0] != "11111111" {
		t.Fatalf("updated = %v", updated)
	}
	if len(skipped) != 0 {
		t.Fatalf("skipped = %v", skipped)
	}
	if len(st.db.Cards) != 4 {
		t.Fatalf("عدد الكروت = %d، المفروض 4", len(st.db.Cards))
	}
	if c := st.db.Cards[normalizeCode("11111111")]; c == nil || c.ProfileID != pid2 {
		t.Fatalf("الكارت القديم ما اتحدّثش: %+v", c)
	}
}

// كارت اشتغل أو عليه استهلاك ما بيتلمسش في الاستيراد.
func TestImportLeavesUsedCardAlone(t *testing.T) {
	st, err := NewStore(filepath.Join(t.TempDir(), "cards.db.json"))
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	pid := st.db.Profiles[0].ID
	pid2 := st.db.Profiles[1].ID
	if _, _, _, err := st.ImportCards(pid, []string{"55555555"}, "قديم"); err != nil {
		t.Fatalf("import: %v", err)
	}
	key := normalizeCode("55555555")
	st.db.Cards[key].FirstUsed = time.Now().Unix() - 3600
	st.db.Cards[key].UsedSec = 600
	st.db.Cards[key].UsedBytes = 1024

	added, updated, skipped, err := st.ImportCards(pid2, []string{"55555555"}, "جديد")
	if err != nil {
		t.Fatalf("import تاني: %v", err)
	}
	if len(added) != 0 || len(updated) != 0 || len(skipped) != 1 {
		t.Fatalf("added=%v updated=%v skipped=%v", added, updated, skipped)
	}
	c := st.db.Cards[key]
	if c.ProfileID != pid || c.UsedSec != 600 || c.UsedBytes != 1024 || c.Note != "قديم" {
		t.Fatalf("الكارت المستعمل اتغيّر: %+v", c)
	}
}

// لو الملف الأساسي مش موجود، السيرفر يشتغل من النسخة الاحتياطية مش من الصفر.
func TestStoreStartsFromBackupWhenMainMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cards.db.json")
	st, err := NewStore(path)
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	if _, _, _, err := st.ImportCards(st.db.Profiles[0].ID, []string{"11111111", "22222222"}, "قديم"); err != nil {
		t.Fatalf("import: %v", err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if err := os.WriteFile(path+".bak", b, 0o600); err != nil {
		t.Fatalf("bak: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatalf("remove: %v", err)
	}

	st2, err := NewStore(path)
	if err != nil {
		t.Fatalf("store تاني: %v", err)
	}
	if !st2.recoveredFromBackup {
		t.Fatalf("ما اشتغلتش من النسخة الاحتياطية")
	}
	if len(st2.db.Cards) != 2 {
		t.Fatalf("عدد الكروت = %d، المفروض 2", len(st2.db.Cards))
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("الملف الأساسي ما رجعش: %v", err)
	}
}

// أي حفظ بيقلل الكروت بشكل فاضح بياخد نسخة أمان الأول.
func TestSnapshotBeforeSharpDrop(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cards.db.json")
	st, err := NewStore(path)
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	codes := []string{"10000001", "10000002", "10000003", "10000004", "10000005",
		"10000006", "10000007", "10000008", "10000009", "10000010"}
	if _, _, _, err := st.ImportCards(st.db.Profiles[0].ID, codes, "قديم"); err != nil {
		t.Fatalf("import: %v", err)
	}
	st.mu.Lock()
	for _, code := range codes[:9] {
		delete(st.db.Cards, normalizeCode(code))
	}
	err = st.saveLocked()
	st.mu.Unlock()
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	snaps, _ := filepath.Glob(path + ".snap-*")
	if len(snaps) == 0 {
		t.Fatalf("مفيش نسخة أمان اتكتبت")
	}
	var db DB
	b, err := os.ReadFile(snaps[len(snaps)-1])
	if err != nil {
		t.Fatalf("read snap: %v", err)
	}
	if err := json.Unmarshal(b, &db); err != nil {
		t.Fatalf("snap مش JSON: %v", err)
	}
	if len(db.Cards) != 10 {
		t.Fatalf("نسخة الأمان فيها %d كارت، المفروض 10", len(db.Cards))
	}
}

// النسخ المؤرخة بتتقصّر على آخر 20.
func TestPruneSnapshots(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cards.db.json")
	st, err := NewStore(path)
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	for i := 0; i < 25; i++ {
		name := path + ".snap-" + time.Unix(int64(1700000000+i), 0).Format("20060102150405")
		if err := os.WriteFile(name, []byte("{}"), 0o600); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	st.mu.Lock()
	st.pruneSnapshotsLocked()
	st.mu.Unlock()
	snaps, _ := filepath.Glob(path + ".snap-*")
	if len(snaps) != 20 {
		t.Fatalf("عدد النسخ = %d، المفروض 20", len(snaps))
	}
}
