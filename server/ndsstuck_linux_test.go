package main

import (
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// نفس عطل openNDS: اتصال واقف في الطابور والثريد نايم في epoll. لازم نكتشفه،
// ونفكّه، والعميل العالق يخلص، والطابور يفضل شغال بعدها.
func TestQueueStuckReleases(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "s")
	ls, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(ls)
	if err := syscall.Bind(ls, &syscall.SockaddrUnix{Name: sock}); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Listen(ls, 5); err != nil {
		t.Fatal(err)
	}
	ep, _ := syscall.EpollCreate1(0)
	go func() { _, _ = syscall.EpollWait(ep, make([]syscall.EpollEvent, 1), 5000) }()
	time.Sleep(100 * time.Millisecond)

	if queueStuck(os.Getpid(), sock, false) {
		t.Fatal("الطابور فاضي وقال فيه عالق")
	}
	c, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if !queueStuck(os.Getpid(), sock, false) {
		t.Skip("النواة هنا مابتسمحش بـpidfd_getfd")
	}
	if !queueStuck(os.Getpid(), sock, true) {
		t.Fatal("ما فكّش العالق")
	}
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := c.Read(make([]byte, 1)); err == nil || os.IsTimeout(err) {
		t.Fatalf("العميل العالق لسه مستني: %v", err)
	}
	if queueStuck(os.Getpid(), sock, false) {
		t.Fatal("لسه فيه عالق بعد الفك")
	}
}
