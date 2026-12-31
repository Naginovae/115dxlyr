package adminweb

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"math"
	"strings"
)

// Search results and direct attachment requests must enforce the same rules.
// The merged index has no item expiry data. It is usable for grants only
// with a matching permanent-items server, verified at admin startup.
func (s *Server) checkAttachment(v *Item) {
	switch {
	case v.ID == 0 || v.ID == 2 || v.ID == math.MaxUint32:
		v.MailReason = "系统保留编号，不能作为附件"
	case v.Kind == "" || v.Source == "" || v.SHA == "":
		v.MailReason = "物品定义不完整"
	case v.Durability > math.MaxUint16:
		v.MailReason = "耐久度超出存档范围"
	case !s.PermanentItems && strings.Contains(v.MailReason, "未校验邮件发放条件"):
		v.MailReason = "该目录不含期限数据，请在永久道具模式下发放"
	default:
		if s.PermanentItems {
			v.Expires, v.MailReason = "", ""
		}
		// Only the direct grant endpoint can allocate space 7 and create a
		// creature instance. Do not enable legacy or CN mail for these items.
		if s.Direct && s.PermanentItems && !v.Stackable && characters.SupportedCreature(v.ID, v.Kind) {
			v.MaxCount = 56
			return
		}
		mailEligibility(v)
	}
	v.MaxCount = maxMailCount(*v)
}

// Computed from immutable PVF columns; the old catalog's mail_reason is only
// a historical restriction, not permanent authorization to reject equipment.
func mailEligibility(v *Item) {
	prior := v.MailReason
	v.MailReason = ""
	if v.Expires != "" || strings.Contains(prior, "限时") {
		v.MailReason = "PVF限定有效期：需要完整有效期实例支持"
		return
	}
	if v.Stackable {
		// The CN emblem page is validated for script-backed box rewards.
		// Keep the existing GM policy for direct grants and legacy mail.
		if v.Kind == "[avatar emblem]" {
			v.MailReason = "徽章暂只支持通过游戏内礼盒领取"
			return
		}
		if _, _, ok := catalog.StackableSlotRange(v.Kind); !ok || v.Kind == "[virtual]" {
			v.MailReason = "特殊背包栏位未适配"
		}
		return
	}
	if strings.Contains(v.Kind, "avatar") {
		switch v.Kind {
		case "[hat avatar]", "[hair avatar]", "[face avatar]", "[coat avatar]", "[pants avatar]", "[shoes avatar]", "[breast avatar]", "[waist avatar]", "[skin avatar]", "[aurora avatar]", "[weapon avatar]", "[aura skin avatar]":
			return
		}
	}
	switch v.Kind {
	case "[weapon]", "[title name]", "[coat]", "[shoulder]", "[pants]", "[shoes]", "[waist]", "[amulet]", "[wrist]", "[ring]", "[support]", "[magic stone]", "[earring]":
		return
	}
	v.MailReason = "特殊容器物品的领取位置未适配"
}
func maxMailCount(v Item) uint32 {
	if v.MailReason != "" {
		return 0
	}
	if !v.Stackable {
		if strings.Contains(v.Kind, "avatar") {
			return 100
		}
		// ClaimMailAssets grants an entire mail atomically. Even an empty
		// equipment page only has slots 9..64.
		return 56
	}
	return min(catalog.EffectiveStackLimit(v.StackLimit), uint32(math.MaxInt32))
}
