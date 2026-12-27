package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const (
	ndsSockPath = "/tmp/ndsctl.sock"
	// نفس الأرقام على كل المعماريات (نداءات جديدة في النواة 5.3 و5.6).
	sysPidfdOpen  = 434
	sysPidfdGetfd = 438
)

// أرقام epoll_wait / epoll_pwait: amd64 وarm64 وarmv7.
var epollWaits = map[string]bool{"232": true, "281": true, "22": true, "252": true, "346": true}

func fdReadable(fd int) bool {
	p := struct {
		fd              int32
		events, revents int16
	}{fd: int32(fd), events: 1}
	var ts syscall.Timespec // صفر: مابنستناش
	n, _, e := syscall.Syscall6(syscall.SYS_PPOLL, uintptr(unsafe.Pointer(&p)), 1,
		uintptr(unsafe.Pointer(&ts)), 0, 0, 0)
	return e == 0 && n == 1 && p.revents&1 != 0
}

// ndsQueueStuck: هل فيه اتصال واقف في طابور ndsctl وopenNDS نايم مستني؟ مع
// release بنسحب الواقف ونقفله.
func ndsQueueStuck(release bool) bool {
	pid := ndsPID("opennds")
	return pid > 0 && queueStuck(pid, ndsSockPath, release)
}

func ndsPID(name string) int {
	files, _ := filepath.Glob("/proc/[0-9]*/comm")
	for _, f := range files {
		if b, err := os.ReadFile(f); err == nil && strings.TrimSpace(string(b)) == name {
			pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(f)))
			return pid
		}
	}
	return 0
}

// threadWaiting: فيه ثريد نايم في epoll. لو ثريد ndsctl شغال فالاتصال اللي في
// الطابور مستني دوره عادي، وسحبه ساعتها كان هيوقف openNDS في accept.
func threadWaiting(pid int) bool {
	files, _ := filepath.Glob(fmt.Sprintf("/proc/%d/task/*/syscall", pid))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if x := strings.Fields(string(b)); len(x) > 0 && epollWaits[x[0]] {
			return true
		}
	}
	return false
}

func queueStuck(pid int, sock string, release bool) bool {
	pfd, _, e := syscall.Syscall(sysPidfdOpen, uintptr(pid), 0, 0)
	if e != 0 {
		return false
	}
	defer syscall.Close(int(pfd))
	fds, _ := os.ReadDir(fmt.Sprintf("/proc/%d/fd", pid))
	for _, x := range fds {
		num, err := strconv.Atoi(x.Name())
		if err != nil {
			continue
		}
		if l, _ := os.Readlink(fmt.Sprintf("/proc/%d/fd/%d", pid, num)); !strings.HasPrefix(l, "socket:") {
			continue
		}
		g, _, e := syscall.Syscall(sysPidfdGetfd, pfd, uintptr(num), 0)
		if e != 0 {
			continue
		}
		ls := int(g)
		sa, err := syscall.Getsockname(ls)
		listening, _ := syscall.GetsockoptInt(ls, syscall.SOL_SOCKET, syscall.SO_ACCEPTCONN)
		if u, ok := sa.(*syscall.SockaddrUnix); err != nil || !ok || u.Name != sock || listening != 1 {
			syscall.Close(ls)
			continue
		}
		defer syscall.Close(ls)
		if !fdReadable(ls) || !threadWaiting(pid) {
			return false
		}
		if release {
			var got []int
			for len(got) < 8 && fdReadable(ls) {
				c, _, err := syscall.Accept(ls)
				if err != nil {
					break
				}
				got = append(got, c)
			}
			// بنقفلهم بعد ما الطابور يفضى: أي ndsctl جديد بيلاقي الطابور فاضي
			for _, c := range got {
				syscall.Close(c)
			}
		}
		return true
	}
	return false
}
