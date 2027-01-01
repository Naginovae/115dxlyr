package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"fmt"
	"time"
)

type titleProgressReceipt567 struct {
	seq  uint16
	q, d uint32
	rem  uint16
}
type titleProgressSession567 struct {
	owner    int64
	receipts []titleProgressReceipt567
}

func (t *titleProgressSession567) progress(s *characters.Store, role int64, r catalog.TitleAchievementRules567, seq uint16, b []byte, lookup ...func(uint32) (catalog.Item, bool)) ([]byte, error) {
	q, d, e := gamewire.ParseTitleAchievement567(b)
	if e != nil {
		return nil, e
	}
	if t.owner != role {
		*t = titleProgressSession567{owner: role}
	}
	for _, v := range t.receipts {
		if v.seq == seq {
			if v.q != q || v.d != d {
				return nil, fmt.Errorf("conflicting title progress replay")
			}
			return gamewire.TitleAchievementReply567(q, v.rem), nil
		}
	}
	rem, e := s.TitleAchievementProgress567(context.Background(), role, r, q, d, time.Now(), lookup...)
	if e != nil {
		return nil, e
	}
	t.receipts = append(t.receipts, titleProgressReceipt567{seq, q, d, rem})
	if len(t.receipts) > 128 {
		t.receipts = t.receipts[len(t.receipts)-128:]
	}
	return gamewire.TitleAchievementReply567(q, rem), nil
}
