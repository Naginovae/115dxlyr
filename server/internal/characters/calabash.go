package characters

import (
	"fmt"
	"math/bits"
	"strings"
	"time"
)

// 56.5.15 Live/Event/Chn/2026/1126_Calabash_Attendance. Slot indices
// on the client are zero-based. The local chat interface uses 1 through 7.
const (
	calabashMinLevel    = 15
	calabashProperGoal  = 2
	calabashDailyLimit  = 2
	calabashSlots       = 7
	calabashWeeks       = 4
	calabashFirstSlot   = 490044423
	calabashFirstWeekly = 490044430
)

// The CTP has a repeating four-week schedule. The permanent local edition
// starts week one on the account's first eligible clear.
type calabashAttendance struct {
	FirstWeek   int64
	Day         int64
	Proper      int
	ChosenToday int
	Mask        uint8
}

func (a *calabashAttendance) refresh(at time.Time) error {
	// The Unix epoch was a Thursday. Shift 06:00 China time to midnight
	// before taking the day number, then groups of seven start on Thursday.
	day := at.Add(8*time.Hour-6*time.Hour).Unix() / 86400
	if day < a.Day || a.FirstWeek > day/7 || day < 7 {
		return fmt.Errorf("invalid calabash calendar")
	}
	if day/7 != a.Day/7 {
		a.Mask = 0
	}
	if day != a.Day {
		a.Day, a.Proper, a.ChosenToday = day, 0, 0
	}
	return nil
}

func (a calabashAttendance) week() int {
	if a.FirstWeek == 0 {
		return 1
	}
	return 1 + int((a.Day/7-a.FirstWeek)%calabashWeeks)
}

func (a *calabashAttendance) clear() {
	if a.FirstWeek == 0 {
		a.FirstWeek = a.Day / 7
	}
	a.Proper = min(calabashProperGoal, a.Proper+1)
}

func (a calabashAttendance) status() string {
	var open strings.Builder
	for i, color := range []rune("红橙黄绿青蓝紫") {
		if a.Mask&(1<<i) == 0 {
			open.WriteByte('1' + byte(i))
			open.WriteRune(color)
		}
	}
	if open.Len() == 0 {
		return fmt.Sprintf("彩莲第%d周已集齐，七色宝葫芦已发邮件。周四6点重置。", a.week())
	}
	return fmt.Sprintf("彩莲第%d周 推荐图%d/2 今日已选%d/2 剩余%s。用 /彩莲 加格号领取，多格以空格分隔。", a.week(), a.Proper, a.ChosenToday, open.String())
}

// Never choose rewards on the player's behalf. A pair is validated as a
// unit, so an invalid second choice cannot spend the first one.
func (a *calabashAttendance) choose(args []string) ([]carnivalPrize, bool, error) {
	if len(args) == 0 || len(args) > calabashDailyLimit {
		return nil, false, carnivalInput("请发送 /彩莲 1 3，选择1到7中的一格或两格。")
	}
	if a.Proper < calabashProperGoal {
		return nil, false, carnivalInput("请先通关2次推荐地下城，再选择彩莲奖励。")
	}
	if a.ChosenToday+len(args) > calabashDailyLimit {
		return nil, false, carnivalInput("彩莲每天最多选择两格。发送 /彩莲 可查看进度。")
	}
	mask := a.Mask
	var awards []carnivalPrize
	for _, arg := range args {
		if len(arg) != 1 || arg[0] < '1' || arg[0] > '7' {
			return nil, false, carnivalInput("请用数字1到7选择彩莲奖励。")
		}
		slot := arg[0] - '1'
		if mask&(1<<slot) != 0 {
			return nil, false, carnivalInput("彩莲格子不能重复选择。发送 /彩莲 可查看可选格子。")
		}
		mask |= 1 << slot
		awards = append(awards, carnivalPrize{"彩莲签到", calabashFirstSlot + uint32(slot), 1})
	}
	a.Mask, a.ChosenToday = mask, a.ChosenToday+len(args)
	complete := bits.OnesCount8(mask) == calabashSlots
	if complete {
		awards = append(awards, carnivalPrize{"彩莲签到", calabashFirstWeekly + uint32(a.week()-1), 1})
	}
	return awards, complete, nil
}

// 1126_Calabash_Minigame [stage list], reward columns 8 and 9.
// Only a server-verified battle outcome may call this, never a chat command
// or an unverified client stage index. Stages 16+ use [infinite][reward].
var calabashStages = [...]struct{ item, count uint32 }{
	{490044447, 1}, {490044448, 1}, {490044449, 2}, {490044450, 1}, {490044451, 1},
	{490044447, 1}, {490044448, 1}, {490044449, 2}, {490044450, 2}, {490044452, 1},
	{490044453, 1}, {490044454, 1}, {490044449, 3}, {490044450, 3}, {490044455, 1},
}

func calabashStagePrize(stage int) carnivalPrize {
	p := carnivalPrize{"葫芦兄弟", 490044456, 1}
	if stage >= 1 && stage <= len(calabashStages) {
		p.item, p.count = calabashStages[stage-1].item, calabashStages[stage-1].count
	}
	return p
}
