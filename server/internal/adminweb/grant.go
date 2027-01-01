package adminweb

import (
	"context"
	"encoding/json"
	"fmt"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

type grantRequest struct {
	Key   string
	Role  int64
	Items []struct {
		Item, Count                uint32
		Reinforcement, AmplifyType byte
	}
}

func (v Item) canGrow() bool {
	return v.attachment(1).CanGrow()
}

// GMAmplification projects the game's base values and rarity weights without
// retaining the archive or equipment/book indexes after GM startup.
func GMAmplification(a *pvf.Archive) (*catalog.Amplification, error) {
	amp, err := catalog.ImportAmplification(a)
	if err != nil {
		return nil, err
	}
	for i, name := range []string{"[physical defense]", "[magical defense]", "[physical attack]", "[magical attack]"} {
		if opt, err := amp.Option(byte(i + 1)); err != nil || opt != name {
			return nil, fmt.Errorf("增幅属性 %d 与当前服务端脚本不匹配", i+1)
		}
	}
	return &catalog.Amplification{
		Source: amp.Source, OptionNames: amp.OptionNames, BaseValues: amp.BaseValues,
		RarityNames: amp.RarityNames, RarityWeights: amp.RarityWeights,
	}, nil
}

// GM can issue an already amplified low-level weapon. The minimum level
// for using a book in-game is separate and remains in RequireAmplifiable.
func (s *Server) resolveGrowth(v Item, count uint32, level, option byte) (characters.MailAttachment, error) {
	a := v.attachment(count)
	if a.Avatar && level == 0 && option == 0 {
		if s.AvatarEquipment == nil {
			return a, fmt.Errorf("missing avatar PVF options")
		}
		def, ok := s.AvatarEquipment.Item(v.ID)
		if !ok || def.Kind != v.Kind {
			return a, fmt.Errorf("invalid avatar PVF part")
		}
		selected, e := s.AvatarEquipment.DefaultAvatarOption(def)
		if e != nil {
			return a, e
		}
		a.Durability = selected
	}
	if level == 0 && option == 0 {
		return a, nil
	}
	if !s.Direct || level > 31 || option > 4 {
		return a, fmt.Errorf("强化或增幅等级应为 0 至 31，请选择有效的增幅属性")
	}
	if !a.CanGrow() {
		return a, fmt.Errorf("物品 %d 不支持强化或增幅", v.ID)
	}
	var value uint16
	if option != 0 {
		amp := s.Amplification
		if amp == nil {
			return a, fmt.Errorf("缺少当前服务端的增幅脚本")
		}
		if v.Rarity == nil || *v.Rarity < 0 || *v.Rarity >= len(amp.RarityNames) {
			return a, fmt.Errorf("物品 %d 缺少可用的品级数据", v.ID)
		}
		var err error
		value, err = amp.InitialValue(option, amp.RarityNames[*v.Rarity])
		if err != nil || value == 0 {
			return a, fmt.Errorf("物品 %d 无法计算增幅属性", v.ID)
		}
	}
	return a.WithGrowth(level, option, value)
}

func (s *Server) beforeWrite(ctx context.Context, role int64) error {
	if role <= 0 {
		return fmt.Errorf("请选择角色")
	}
	if s.CheckTarget != nil {
		if err := s.CheckTarget(); err != nil {
			return err
		}
	}
	if s.Backup != nil {
		if _, err := s.Backup(ctx); err != nil {
			return fmt.Errorf("存档备份失败，本次未写入 (%w)", err)
		}
	}
	return s.Store.OpenAdmin(ctx)
}
func (s *Server) grant(ctx context.Context, req grantRequest) (any, error) {
	if len(req.Items) < 1 || len(req.Items) > 16 {
		return nil, fmt.Errorf("请选择 1 至 16 种物品")
	}
	var gifts []characters.AdminGift
	for _, p := range req.Items {
		v, err := s.item(ctx, p.Item)
		if err != nil {
			return nil, fmt.Errorf("目录中无法读取物品 %d (%w)", p.Item, err)
		}
		if v.MailReason != "" {
			return nil, fmt.Errorf("%s", v.MailReason)
		}
		if p.Count == 0 || p.Count > v.MaxCount || v.Durability > 65535 {
			return nil, fmt.Errorf("物品 %d 数量或耐久超出上限", v.ID)
		}
		growth, err := s.resolveGrowth(v, 1, p.Reinforcement, p.AmplifyType)
		if err != nil {
			return nil, err
		}
		gifts = append(gifts, characters.AdminGift{
			Template: v.ID, Count: p.Count, Kind: v.Kind, Name: v.Name, Stackable: v.Stackable, Avatar: growth.Avatar,
			Durability: growth.Durability, StackLimit: v.StackLimit, Reinforcement: p.Reinforcement,
			AmplifyType: growth.AmplifyType, AmplifyValue: growth.AmplifyValue,
		})
	}
	if err := s.beforeWrite(ctx, req.Role); err != nil {
		return nil, err
	}
	result, err := s.Store.AdminGrant(ctx, req.Key, req.Role, gifts)
	return json.RawMessage(result), err
}
