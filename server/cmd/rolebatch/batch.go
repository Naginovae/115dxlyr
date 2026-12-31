package main

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

//go:embed jobs.json
var jobData []byte

//go:embed gifts.json
var giftData []byte

//go:embed armory.json
var armoryData []byte

const account = "local-stage1"
const maxAmp = 31

type job struct {
	ID         int       `json:"id"`
	Profession byte      `json:"profession"`
	Growth     byte      `json:"growth"`
	Group      string    `json:"group"`
	Names      [4]string `json:"names"`
	Physical   bool      `json:"physical"`
}
type gift struct {
	Item   uint32 `json:"item"`
	Name   string `json:"name"`
	Count  uint32 `json:"count"`
	Kind   string `json:"kind"`
	Amp    bool   `json:"amp"`
	Pet    bool   `json:"pet"`
	Direct bool   `json:"direct"`
}
type player struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	Job        int       `json:"job"`
	Title      string    `json:"title"`
	Profession byte      `json:"profession"`
	Growth     byte      `json:"growth"`
	Level      byte      `json:"level"`
	Special    bool      `json:"special"`
	Pets       [6]uint32 `json:"pets"`
}
type state struct {
	Account string   `json:"account"`
	DB      string   `json:"db"`
	Limit   int      `json:"limit"`
	Online  bool     `json:"online"`
	Roles   []player `json:"roles"`
	Jobs    []job    `json:"jobs"`
	Gifts   []gift   `json:"gifts"`
	MaxAmp  int      `json:"maxAmp"`
}
type choice struct {
	Job  int    `json:"job"`
	Name string `json:"name"`
}
type request struct {
	Action   string   `json:"action"`
	Create   []choice `json:"create"`
	IDs      []int64  `json:"ids"`
	WithGift bool     `json:"withGift"`
	Amp      int      `json:"amp"`
}
type target struct {
	id    int64
	name  string
	job   job
	owned [6]uint32
}
type plan struct {
	Ticket   string   `json:"ticket"`
	Summary  string   `json:"summary"`
	Targets  []string `json:"targets"`
	Warnings []string `json:"warnings"`
	req      request
	rows     []target
	expires  time.Time
	stamp    string
}
type result struct {
	Summary  string   `json:"summary"`
	Backup   string   `json:"backup"`
	Warnings []string `json:"warnings"`
}
type app struct {
	path, catalog string
	policy        characters.Policy
	jobs          []job
	gifts         []gift
	credits       []characters.ArmoryCredit
	pending       *plan
	kit           *characters.V5RoleKit
}

func (a *app) presets() error {
	var seed [][2]uint32
	for _, d := range []struct {
		data []byte
		out  any
	}{{jobData, &a.jobs}, {giftData, &a.gifts}, {armoryData, &seed}} {
		if err := json.Unmarshal(d.data, d.out); err != nil {
			return err
		}
	}
	if len(a.jobs) != 69 || len(a.gifts) != 76 || len(seed) != 12 {
		return fmt.Errorf("内置 V5 清单不完整")
	}
	pets := map[uint32]bool{}
	for i := range a.gifts {
		g := &a.gifts[i]
		g.Pet = characters.IsCreatureKind(g.Kind)
		g.Direct = g.Pet || g.Kind == "[aurora avatar]"
		if g.Pet {
			if g.Count != 1 || g.Amp || pets[g.Item] || !characters.SupportedCreature(g.Item, g.Kind) {
				return fmt.Errorf("宠物清单配置错误 %d", g.Item)
			}
			pets[g.Item] = true
		}
	}
	if len(pets) != 6 {
		return fmt.Errorf("宠物清单缺失")
	}
	for _, v := range seed {
		a.credits = append(a.credits, characters.ArmoryCredit{Template: v[0], Count: v[1], Maximum: v[1]})
	}
	return nil
}
func (a *app) preview(ctx context.Context, req request) (*plan, error) {
	a.pending = nil
	s, stamp, err := a.inspect(ctx)
	if err != nil {
		return nil, err
	}
	if s.Online {
		return nil, errBusy
	}
	if req.Amp < 0 || req.Amp > maxAmp {
		return nil, fmt.Errorf("增幅等级需在 0 到 %d 之间", maxAmp)
	}
	p := &plan{req: req, stamp: stamp, Warnings: []string{}}
	names := map[string]bool{}
	players := map[int64]player{}
	for _, r := range s.Roles {
		names[strings.ToLower(r.Name)] = true
		players[r.ID] = r
	}
	switch req.Action {
	case "create":
		if len(req.Create) == 0 || len(req.IDs) != 0 {
			return nil, fmt.Errorf("请选择新建职业")
		}
		if len(req.Create)+len(s.Roles) > s.Limit {
			return nil, fmt.Errorf("最多 %d 个角色，尚有 %d 个空位", s.Limit, s.Limit-len(s.Roles))
		}
		for _, c := range req.Create {
			if c.Job < 1 || c.Job > len(a.jobs) {
				return nil, fmt.Errorf("未知转职编号 %d", c.Job)
			}
			if !characters.ValidName(c.Name) {
				return nil, fmt.Errorf("角色名 %q 无效，请使用 GBK 1～31 字节且首尾不含空白的名字", c.Name)
			}
			k := strings.ToLower(c.Name)
			if names[k] {
				return nil, fmt.Errorf("角色名 %q 重复，请改名", c.Name)
			}
			names[k] = true
			p.rows = append(p.rows, target{name: c.Name, job: a.jobs[c.Job-1]})
		}
		p.Summary = fmt.Sprintf("新建 %d 个 115 级三觉角色，完成后共 %d / %d 个角色", len(p.rows), len(s.Roles)+len(p.rows), s.Limit)
		if len(s.Roles)+len(p.rows) > characters.CurrentClientCharacterSlots {
			p.Warnings = append(p.Warnings, "超过 32 个角色，请使用 V5 服务端启动。旧版无法下发扩展角色列表。")
		}
	case "gift", "pets", "repair":
		if len(req.IDs) == 0 || len(req.Create) != 0 || req.WithGift != (req.Action != "repair") || (req.Action == "pets" && req.Amp != 0) {
			return nil, fmt.Errorf("请单独选择要处理的已有角色")
		}
		missing := 0
		for _, id := range req.IDs {
			r, ok := players[id]
			if !ok || id <= 0 {
				return nil, fmt.Errorf("角色 %d 不存在或重复选择", id)
			}
			if r.Job == 0 || r.Special {
				return nil, fmt.Errorf("%s 不支持此操作", r.Name)
			}
			delete(players, id)
			if req.Action == "pets" {
				names := []string{}
				for _, g := range a.gifts {
					if g.Pet && !slices.Contains(r.Pets[:], g.Item) {
						names = append(names, g.Name)
					}
				}
				if len(names) == 0 {
					continue
				}
				missing += len(names)
				p.Targets = append(p.Targets, fmt.Sprintf("%s · 补 %d 项（%s）", r.Name, len(names), strings.Join(names, "、")))
			}
			p.rows = append(p.rows, target{id: id, name: r.Name, job: a.jobs[r.Job-1], owned: r.Pets})
		}
		if req.Action == "repair" {
			p.Summary = fmt.Sprintf("修复 %d 个已有角色到 115 级三觉", len(p.rows))
			p.Warnings = append(p.Warnings, "将完成新手引导、对应职业主线和槽位前置任务，不发跳过的任务奖励。保留已有装备与金币。")
		} else if req.Action == "pets" {
			if missing == 0 {
				return nil, fmt.Errorf("所选角色已拥有全部 6 项宠物及宠物装备，无需补发")
			}
			p.Summary = fmt.Sprintf("给 %d 个已有角色补齐宠物及宠物装备，共 %d 项", len(p.rows), missing)
			p.Warnings = append(p.Warnings, "直接放入宠物栏，跳过已有及已穿戴的物品。不会重复发送毕业邮件或光环。")
			if skipped := len(req.IDs) - len(p.rows); skipped > 0 {
				p.Warnings = append(p.Warnings, fmt.Sprintf("已跳过 %d 个拥有全部 6 项的角色。", skipped))
			}
		} else {
			p.Summary = fmt.Sprintf("给 %d 个已有角色补发毕业道具", len(p.rows))
			p.Warnings = append(p.Warnings, "会再发一整套。之前收到 70 项的角色，可改选「补宠物」单独补齐缺少的物品。")
		}
	default:
		return nil, fmt.Errorf("未知操作")
	}
	if req.Action != "pets" {
		for _, r := range p.rows {
			label := r.name + " · " + r.job.Names[0]
			if req.WithGift {
				if r.job.Physical {
					label += " · 力量"
				} else {
					label += " · 智力"
				}
			}
			p.Targets = append(p.Targets, label)
		}
	}
	if req.WithGift && req.Action != "pets" {
		p.Summary += fmt.Sprintf("，每人 76 项，增幅 +%d", req.Amp)
		p.Warnings = append(p.Warnings, "每人 69 项拆分为 78 封邮件，光环直接进装扮栏，3 只宠物和 3 件宠物装备直接进宠物栏。")
	}
	if stamp == "" {
		p.Warnings = append(p.Warnings, "此目录尚无存档，确认后将创建新存档。若原来有角色，请取消并核对服务端目录。")
	}
	p.Ticket = rand.Text()
	p.expires = time.Now().Add(5 * time.Minute)
	a.pending = p
	return p, nil
}

func (a *app) attachments(p *plan) (map[bool][]characters.MailAttachment, error) {
	sets := map[bool][]characters.MailAttachment{}
	if !p.req.WithGift {
		return sets, nil
	}
	archive, err := pvf.OpenScriptCache(filepath.Join(a.catalog, "scripts-conquest.db"))
	if err != nil {
		return nil, err
	}
	defer archive.Close()
	archive.SetPermanentItems(true)
	var gifts []characters.V5Gift
	for _, g := range a.gifts {
		if p.req.Action != "pets" || g.Pet {
			gifts = append(gifts, characters.V5Gift{Template: g.Item, Count: g.Count, Amplify: g.Amp})
		}
	}
	for _, r := range p.rows {
		magic := !r.job.Physical && p.req.Action != "pets"
		if _, ok := sets[magic]; ok {
			continue
		}
		sets[magic], err = characters.ResolveV5Gifts(archive, gifts, byte(p.req.Amp), magic)
		if err != nil {
			return nil, fmt.Errorf("解析道具失败 %w", err)
		}
	}
	return sets, nil
}

func (a *app) execute(ctx context.Context, path string, p *plan) (summary string, err error) {
	if (p.req.Action == "create" || p.req.Action == "repair") && a.kit == nil {
		a.kit, err = characters.LoadV5RoleKit(a.catalog)
		if err != nil {
			return "", err
		}
	}
	sets, err := a.attachments(p)
	if err != nil {
		return "", err
	}
	store, err := characters.Open(path, a.policy)
	if err != nil {
		return "", err
	}
	defer func() {
		if e := store.Close(); err == nil {
			err = e
		}
	}()
	if p.req.WithGift {
		for _, open := range []func(context.Context) error{store.OpenGameplay, store.OpenAdmin, store.OpenMail} {
			if err := open(ctx); err != nil {
				return "", err
			}
		}
	}
	var total characters.V5Delivery
	for i, row := range p.rows {
		id := row.id
		switch p.req.Action {
		case "create":
			r, e := store.V5Create(ctx, a.kit, row.name, row.job.Profession, row.job.Growth)
			if e != nil {
				return "", fmt.Errorf("%s 建号失败 %w", row.name, e)
			}
			id = r.ID
			stock, _, e := store.Armory(ctx, id, a.credits)
			if e != nil {
				return "", fmt.Errorf("%s 装备库初始化失败 %w", row.name, e)
			}
			if len(stock) != len(a.credits) {
				return "", fmt.Errorf("%s 装备库数据不全", row.name)
			}
		case "repair":
			if _, e := store.V5Repair(ctx, a.kit, id); e != nil {
				return "", fmt.Errorf("%s 修复失败 %w", row.name, e)
			}
		}
		if p.req.WithGift {
			items := sets[!row.job.Physical]
			if p.req.Action == "pets" {
				items = nil
				for _, it := range sets[false] {
					if !characters.SupportedCreature(it.Template, it.Kind) {
						return "", fmt.Errorf("脚本道具 %d 非宠物或宠物装备", it.Template)
					}
					if !slices.Contains(row.owned[:], it.Template) {
						items = append(items, it)
					}
				}
			}
			d, e := store.DeliverV5Gifts(ctx, id, p.Ticket, items)
			if e != nil {
				return "", fmt.Errorf("%s 补发失败 %w", row.name, e)
			}
			if d.Mail+d.Auras+d.Pets+d.Artifacts != len(items) {
				return "", fmt.Errorf("检测到重复批次或道具数量不符")
			}
			total.Mail += d.Mail
			total.Auras += d.Auras
			total.Pets += d.Pets
			total.Artifacts += d.Artifacts
		}
		if i%10 == 9 {
			fmt.Printf("正在处理存档副本 %d / %d\n", i+1, len(p.rows))
		}
	}
	rows, err := store.List(ctx)
	if err != nil {
		return "", err
	}
	if _, err := characters.List(rows); err != nil {
		return "", fmt.Errorf("角色列表校验失败 %w", err)
	}
	summary = p.Summary
	if total.Mail != 0 {
		summary += fmt.Sprintf("。共写入 %d 封邮件、%d 件光环", total.Mail, total.Auras)
	}
	if total.Pets+total.Artifacts > 0 {
		summary += fmt.Sprintf("。宠物栏已收到 %d 只宠物、%d 件宠物装备", total.Pets, total.Artifacts)
	}
	return summary, nil
}
