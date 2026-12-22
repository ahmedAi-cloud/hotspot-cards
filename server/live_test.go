package main

import "testing"

func client(in, out string) ndsClient {
	return ndsClient{Download: in, Upload: out, State: "Authenticated"}
}

// الفرق ÷ الزمن = السرعة، والتنعيم بيمنع الرقص
func TestLiveMeterComputesRates(t *testing.T) {
	l := newLiveMeter()
	// 100 كيلوبايت/ث تحميل و20 كيلوبايت/ث رفع
	l.update(map[string]ndsClient{"aa:bb:cc:00:00:01": client("0", "0")}, 1000)
	l.update(map[string]ndsClient{"aa:bb:cc:00:00:01": client("102400", "20480")}, 1001)
	down, up := l.speeds("AA:BB:CC:00:00:01", 1001)
	if down != 102400 || up != 20480 {
		t.Fatalf("السرعة = %d/%d، المفروض 102400/20480", down, up)
	}
	// عيّنة تانية بنفس المعدل: القيمة تفضل قريبة (تنعيم)
	l.update(map[string]ndsClient{"aa:bb:cc:00:00:01": client("204800", "40960")}, 1002)
	down, up = l.speeds("aa:bb:cc:00:00:01", 1002)
	if down < 90000 || down > 110000 {
		t.Fatalf("التنعيم غلط: down=%d", down)
	}
	if up < 18000 || up > 22000 {
		t.Fatalf("التنعيم غلط: up=%d", up)
	}
}

// العميل اللي بيقطع: مفيش قيمة جديدة، والقيمة القديمة بتتجمد على صفر بعد 5 ثواني
func TestLiveMeterFreezesAndForgets(t *testing.T) {
	l := newLiveMeter()
	l.update(map[string]ndsClient{"aa:bb:cc:00:00:02": client("0", "0")}, 2000)
	l.update(map[string]ndsClient{"aa:bb:cc:00:00:02": client("512000", "0")}, 2001)
	if down, _ := l.speeds("aa:bb:cc:00:00:02", 2001); down != 512000 {
		t.Fatalf("down=%d", down)
	}
	// بعد 6 ثواني من غير عيّنة: صفر
	if down, _ := l.speeds("aa:bb:cc:00:00:02", 2007); down != 0 {
		t.Fatalf("القيمة ما تجمدتش على صفر: %d", down)
	}
	// ولو العميل خرج من القايمة، بيتنسي خالص
	l.update(map[string]ndsClient{}, 2008)
	if down, _ := l.speeds("aa:bb:cc:00:00:02", 2008); down != 0 {
		t.Fatalf("العميل القديم لسه في الذاكرة: %d", down)
	}
}

// عداد بيرجع لورا (جلسة جديدة): بنبدأ من جديد بدل ما نطلع رقم سالب
func TestLiveMeterHandlesCounterReset(t *testing.T) {
	l := newLiveMeter()
	l.update(map[string]ndsClient{"aa:bb:cc:00:00:03": client("900000", "0")}, 3000)
	l.update(map[string]ndsClient{"aa:bb:cc:00:00:03": client("1000", "0")}, 3001)
	if down, _ := l.speeds("aa:bb:cc:00:00:03", 3001); down != 0 {
		t.Fatalf("بعد تصفير العداد: %d، المفروض 0", down)
	}
	// وبعد كده بيمشي عادي
	l.update(map[string]ndsClient{"aa:bb:cc:00:00:03": client("513000", "0")}, 3002)
	if down, _ := l.speeds("aa:bb:cc:00:00:03", 3002); down != 512000 {
		t.Fatalf("بعد التصفير: %d، المفروض 512000", down)
	}
}
