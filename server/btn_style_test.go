package main

import (
	"strings"
	"testing"
)

// زرار «كمل» في تصميم حالة مخصص مافيهوش لون .btn لازم ياخد شكل البوابة، وأي
// .btn في التصميم نفسه بييجي بعده فبيغلبه. من غير زرار الصفحة زي ما هي.
func TestStatusTemplateButtonStyle(t *testing.T) {
	const tpl = `<html><head><style>.btn{color:blue}</style></head><body>{{msg}}{{usage}}{{extra}}</body></html>`
	s := testServer(t)
	st := s.store.Settings()
	st.PortalStatus = tpl
	p := s.store.Profiles()[0]
	codes, _ := s.store.GenerateCards(p.ID, 1, "b", "")
	c, _ := s.store.Card(codes[0])
	info := fasInfo{ClientIP: "10.0.13.1", ClientMAC: "AA:BB:CC:00:13:01"}

	page := s.portalStatus(st, info, nil, c, &p, resumeMsg, toneNote, s.resumeBtn(info))
	ours, theirs := strings.Index(page, btnStyle), strings.Index(page, ".btn{color:blue}")
	if ours < 0 || theirs < ours {
		t.Fatalf("شكل الزرار ناقص أو بيغلب التصميم: %d %d", ours, theirs)
	}
	if page := s.portalStatus(st, info, nil, c, &p, "", toneOK, ""); strings.Contains(page, btnStyle) {
		t.Fatal("ستايل زرار في صفحة من غير زرار")
	}
}
