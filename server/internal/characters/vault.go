package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
)

// 个人金库(客户端的容器类型 2)。
//
// 【本机取证 · CN DNF.exe 55.9.19.0,SHA-256 2389F44A…,全部静态】
//
//   - ITEM_LIST/NOTI13 处理器 `0x14572d5c0`:先读一个 u8 列表号;`0x14572d62f` 与 2 比较,
//     命中后 `0x14572d63a` 读一个 u16(**容量**),`0x14572d6e1` 把它交给 `0x146d87c50`
//     换算成一based 库存等级(表 `0x14e58eff0`,首档 8 格;等级写进全局 `0x14f9ecb8c`,
//     `146d7d1f0` 按等级取名字表)。随后 `0x14572d9b0` **无条件**读 u16 条数,
//     `0x14572db1e` 起每条读 **212 字节**(`0x147244330`,edx=0xd4)。
//   - 空间 2 的行**不带**那 4 字节扩展:`0x14572db6e` 的 `dec al / test al,0xfd` 只对
//     列表号 1 与 3(装扮栏/穿戴栏)成立,所以金库行就是纯 212 字节记录。
//   - NOTI14 处理器 `0x14573FC40`:`0x14573fcbc` 读 u8 空间号 → `0x14573fcd0`
//     用 `0x145eb7fd0(空间号)` 取容器(**按空间号通用查询,没有白名单**)→
//     `0x14573fcc6` 读 u16 条数 → `0x14573fd4c`(edx=0xd4)每条 212 字节。
//     即空间 2 的增量刷新与空间 0/3 同形。
//   - 槽位清空必须用 `^uint32(0)` 模板(gamewire.EmptyItemRecord),
//     与 NOTI14 读取器"item+2 == -1 才算删格"的判定一致。
//
// 参考实现(美服 115us,仓库 115-main 的 `docs/protocol/next42-personal-vault.md`)记录同一
// 容器号 2、同一套字段序与同一条"清空要用 -1"的判定;但它的记录长度是 **181 字节**、
// 本机是 **212 字节**,包长与行内容一律以本机 EXE 为准,不照搬它的数字。

// VaultSpace 是客户端物品移动/列表里的个人金库容器号。
const VaultSpace byte = 2

// VaultEndpoint 是一次金库移动的一端(空间 + 格号 + 客户端声称的模板号)。
type VaultEndpoint struct {
	Space    byte
	Slot     uint16
	Template uint32
}

// VaultMoveResult 是两个端点在提交后的真实状态,供网关回 NOTI14(空间 2/0 各一条)。
type VaultMoveResult struct {
	Rows    [2]Item
	Present [2]bool
	Amount  uint32
	// Endpoints 与 Rows 同序,是**规范化之后**的两端(0 号源、1 号目标)。
	// 客户端请求里的空槽可能排在前面,规范化会交换两端,所以网关不能拿请求的
	// From/To 去对应 Rows,必须用这里的空间/格号分发增量包。
	Endpoints [2]VaultEndpoint
}

type vaultQuerier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// 装备实例仍留在既有的 items 表，金库空间为 2、49、12。
// 这样物品 id 与 item_random_options 的关联不会因为"挪进金库"而丢失;
// 个人一库和账号库的堆叠物以正负不同的归属编号区分，二库单独存放。
func (s *Store) ensureVaultTables(ctx context.Context, q vaultQuerier) error {
	if err := preserveVaultOwnersCN(ctx, q); err != nil {
		return err
	}
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS second_vaults(character_id INTEGER PRIMARY KEY,slots INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS second_vault_stackables(character_id INTEGER NOT NULL,slot INTEGER NOT NULL,template INTEGER NOT NULL,quantity INTEGER NOT NULL,PRIMARY KEY(character_id,slot))`,
		`CREATE TABLE IF NOT EXISTS cn_account_vaults(id INTEGER PRIMARY KEY AUTOINCREMENT, account TEXT NOT NULL UNIQUE, slots INTEGER NOT NULL DEFAULT 0, gold INTEGER NOT NULL DEFAULT 0)`,
		`CREATE TABLE IF NOT EXISTS character_vaults(character_id INTEGER PRIMARY KEY,slots INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS vault_stackables(character_id INTEGER NOT NULL,slot INTEGER NOT NULL,template INTEGER NOT NULL,quantity INTEGER NOT NULL,PRIMARY KEY(character_id,slot))`,
	} {
		if _, e := q.ExecContext(ctx, stmt); e != nil {
			return e
		}
	}
	return nil
}

func (s *Store) vaultSlots(ctx context.Context, q vaultQuerier, role int64) (uint16, error) {
	var slots int
	e := q.QueryRowContext(ctx, "SELECT slots FROM character_vaults WHERE character_id=?", role).Scan(&slots)
	if e == sql.ErrNoRows {
		slots = int(s.policy.InitialVaultSlots)
		if _, e = q.ExecContext(ctx, "INSERT INTO character_vaults(character_id,slots) VALUES(?,?) ON CONFLICT(character_id) DO NOTHING", role, slots); e != nil {
			return 0, e
		}
	} else if e != nil {
		return 0, e
	}
	if (slots == 0 || slots == 8) && s.vaultRules != nil {
		if _, e = q.ExecContext(ctx, "UPDATE character_vaults SET slots=? WHERE character_id=? AND slots IN (0,8)", cnVaultFloor, role); e != nil {
			return 0, e
		}
		slots = cnVaultFloor
	}
	if slots <= 0 || slots > 0xffff {
		return 0, fmt.Errorf("vault capacity outside native range")
	}
	return uint16(slots), nil
}

// Vault 返回金库容量与全部存货(按格号升序),供进游戏时的 NOTI13 整包使用。
func (s *Store) Vault(ctx context.Context, role int64) (uint16, []Item, error) {
	page, e := s.VaultPage(ctx, role, VaultSpace)
	return page.Capacity, page.Items, e
}

func stackTable(space byte) string {
	switch space {
	case VaultSpace, AccountVaultSpace:
		return "vault_stackables"
	case SecondVaultSpace:
		return "second_vault_stackables"
	}
	return "stackable_items"
}

func sortVaultItems(items []Item) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j-1].Slot > items[j].Slot; j-- {
			items[j-1], items[j] = items[j], items[j-1]
		}
	}
}

// spaceItemAt 读取某个容器格位上的物品。空间 0 复用既有的背包读取
// (items 表空间 0 + stackable_items),空间 2 读金库(items 空间 2 + vault_stackables)。
func spaceItemAt(ctx context.Context, tx *sql.Tx, role int64, space byte, slot uint16) (Item, bool, error) {
	if IsVaultSpace(space) {
		i := Item{Space: space, Slot: slot}
		e := tx.QueryRowContext(ctx, "SELECT template,quantity FROM "+stackTable(space)+" WHERE character_id=? AND slot=?", role, slot).Scan(&i.Template, &i.Quantity)
		if e == nil {
			return i, true, nil
		}
		if e != sql.ErrNoRows {
			return i, false, e
		}
		// 空间 2 的装备实例仍存在 items 表里,必须把 id 一起读出来:跨容器搬运时
		// 靠 id 原地改 space/slot,id 丢了就会被当成"实例不存在"而拒绝取出。
		e = tx.QueryRowContext(ctx, "SELECT id,template,durability FROM items WHERE character_id=? AND space=? AND slot=?", role, space, slot).Scan(&i.ID, &i.Template, &i.Durability)
		if e == sql.ErrNoRows {
			return i, false, nil
		}
		return i, e == nil, e
	}
	i, ok, e := bagItem(ctx, tx, role, slot)
	i.Space = space
	return i, ok, e
}

func clearSpaceSlot(ctx context.Context, tx *sql.Tx, role int64, space byte, slot uint16) error {
	_, e := tx.ExecContext(ctx, "DELETE FROM "+stackTable(space)+" WHERE character_id=? AND slot=?", role, slot)
	return e
}

func writeStackable(ctx context.Context, tx *sql.Tx, role int64, space byte, slot uint16, template, quantity uint32) error {
	if space == 0 {
		if _, shared, err := creditSharedCN(ctx, tx, role, template, quantity); shared || err != nil {
			return err
		}
	}
	_, e := tx.ExecContext(ctx, "INSERT INTO "+stackTable(space)+"(character_id,slot,template,quantity) VALUES(?,?,?,?) ON CONFLICT(character_id,slot) DO UPDATE SET template=excluded.template,quantity=excluded.quantity", role, slot, template, quantity)
	return e
}

func relocateVaultEquipment(ctx context.Context, tx *sql.Tx, id, from, to int64, ep VaultEndpoint) error {
	result, e := tx.ExecContext(ctx, "UPDATE items SET character_id=?,space=?,slot=? WHERE id=? AND character_id=?", to, ep.Space, ep.Slot, id, from)
	if e != nil {
		return e
	}
	if n, e := result.RowsAffected(); e != nil || n != 1 {
		return fmt.Errorf("vault equipment changed")
	}
	if from != to {
		_, e = tx.ExecContext(ctx, "UPDATE item_growth SET character_id=? WHERE item_id=? AND character_id=?", to, id, from)
	}
	return e
}

func (s *Store) canVaultMove(def catalog.Item, from, to byte) bool {
	if !IsVaultSpace(to) || from == to {
		return true
	}
	if def.Kind == "[quest]" || def.Kind == "[odd]" || def.ID == 1 {
		return false
	}
	if s.vaultScripts != nil {
		return s.vaultScripts.CanDepositInVault(def, to == AccountVaultSpace)
	}
	return to != AccountVaultSpace || len(def.Source.Cells) > 0 && catalog.CanDepositVaultScript(def.Source, def.Stackable, true)
}

// vaultPlaceable 判定某个格位能不能放这件物品:空间 2 只受容量限制(金库本身不分页),
// 空间 0 沿用 clientside 已经实测过的分页规则(见 compatibleBagSlot 的取证注释)。
func vaultPlaceable(space byte, def catalog.Item, slot uint16, vaultSlots uint16) bool {
	if IsVaultSpace(space) {
		return int(slot) < int(vaultSlots)
	}
	return compatibleBagSlot(def, slot)
}

// MoveVaultSlot 处理"背包↔金库"和"金库内部"的移动(CMD19 里的空间 2 分支)。
// 事务内完成两端写入,装备保留实例 id(整行改 space/slot),可堆叠物按 PVF 上限合并。
func (s *Store) MoveVaultSlot(ctx context.Context, role int64, src, dst VaultEndpoint, amount uint32, lookup func(uint32) (catalog.Item, bool)) (VaultMoveResult, error) {
	var out VaultMoveResult
	if role <= 0 {
		return out, fmt.Errorf("vault move owner required")
	}
	if !IsVaultSpace(src.Space) && !IsVaultSpace(dst.Space) {
		return out, fmt.Errorf("vault move requires the vault container")
	}
	if (!IsVaultSpace(src.Space) && src.Space != 0) || (!IsVaultSpace(dst.Space) && dst.Space != 0) {
		return out, fmt.Errorf("unsupported vault move spaces %d->%d", src.Space, dst.Space)
	}
	if src.Space == dst.Space && src.Slot == dst.Slot {
		return out, fmt.Errorf("identical vault slots")
	}
	if (src.Space == 0 || dst.Space == 0) && (src.Template == 1 || dst.Template == 1) {
		return out, fmt.Errorf("revive coins have a fixed wallet slot")
	}
	if lookup == nil {
		return out, fmt.Errorf("vault move requires an item catalog")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if e = s.ensureVaultTables(ctx, tx); e != nil {
		return out, e
	}
	from, e := s.vaultAddress(ctx, tx, role, src.Space)
	if e != nil {
		return out, e
	}
	to, e := s.vaultAddress(ctx, tx, role, dst.Space)
	if e != nil {
		return out, e
	}
	a, ap, e := spaceItemAt(ctx, tx, from.owner, src.Space, src.Slot)
	if e != nil {
		return out, e
	}
	b, bp, e := spaceItemAt(ctx, tx, to.owner, dst.Space, dst.Slot)
	if e != nil {
		return out, e
	}
	if a.Template != src.Template || b.Template != dst.Template {
		return out, fmt.Errorf("stale vault move identities")
	}
	if !ap && !bp {
		return out, fmt.Errorf("both vault slots empty")
	}
	if !ap {
		a, b, ap, bp = b, a, bp, ap
		src, dst = dst, src
		from, to = to, from
	}
	if dst.Space == 0 {
		if e = checkInventoryDestination(ctx, tx, role, dst.Slot); e != nil {
			return out, e
		}
	}
	def, ok := lookup(a.Template)
	if !ok {
		return out, fmt.Errorf("vault item is absent from the source catalog")
	}
	if def.ID != a.Template || def.Stackable != (a.ID == 0) || !s.canVaultMove(def, src.Space, dst.Space) || !vaultPlaceable(src.Space, def, src.Slot, from.slots) || !vaultPlaceable(dst.Space, def, dst.Slot, to.slots) {
		return out, fmt.Errorf("source item is not allowed in this container slot")
	}
	if bp {
		other, ok := lookup(b.Template)
		if !ok || other.ID != b.Template || other.Stackable != (b.ID == 0) || !s.canVaultMove(other, dst.Space, src.Space) || other.Stackable != def.Stackable ||
			!vaultPlaceable(dst.Space, other, dst.Slot, to.slots) || !vaultPlaceable(src.Space, other, src.Slot, from.slots) {
			return out, fmt.Errorf("destination item is not allowed in the source container slot")
		}
	}
	if !def.Stackable {
		if amount > 1 {
			return out, fmt.Errorf("equipment is not a stack")
		}
		if a.ID == 0 {
			return out, fmt.Errorf("vault equipment instance is missing")
		}
		if bp && b.ID == 0 {
			return out, fmt.Errorf("vault equipment destination is missing its instance")
		}
		// 中转惯例与 MoveBagSlotsWith 一致:先把源实例停到本空间 -1,再把目标实例
		// 挪到源格,最后把源实例写到目标格,避免 (character_id,space,slot) 唯一键碰撞。
		if _, e = tx.ExecContext(ctx, "UPDATE items SET slot=-1 WHERE id=? AND character_id=?", a.ID, from.owner); e != nil {
			return out, e
		}
		if bp {
			if e = relocateVaultEquipment(ctx, tx, b.ID, to.owner, from.owner, src); e != nil {
				return out, e
			}
		}
		if e = relocateVaultEquipment(ctx, tx, a.ID, from.owner, to.owner, dst); e != nil {
			return out, e
		}
		out.Amount = 1
	} else {
		// StackLimit == 0 表示来源 PVF 缺省/零 [stack limit]；旧端 1.1.0
		// 运行期回退全局配置 +0x53C=1,000,000 (catalog.DefaultStackLimit)。
		limit := catalog.EffectiveStackLimit(def.StackLimit)
		if a.Quantity == 0 || a.Quantity > limit {
			return out, fmt.Errorf("vault source stack violates the PVF limit")
		}
		moved := amount
		if moved == 0 {
			moved = a.Quantity
		}
		if moved > a.Quantity {
			return out, fmt.Errorf("insufficient vault source quantity")
		}
		if bp && b.Template != a.Template {
			other, ok := lookup(b.Template)
			if !ok {
				return out, fmt.Errorf("vault destination item is absent from the source catalog")
			}
			otherLimit := catalog.EffectiveStackLimit(other.StackLimit)
			if b.Quantity == 0 || b.Quantity > otherLimit {
				return out, fmt.Errorf("vault destination stack violates the PVF limit")
			}
			if moved != a.Quantity {
				return out, fmt.Errorf("partial swap of different stacks unsupported")
			}
			if e = clearSpaceSlot(ctx, tx, from.owner, src.Space, src.Slot); e != nil {
				return out, e
			}
			if e = clearSpaceSlot(ctx, tx, to.owner, dst.Space, dst.Slot); e != nil {
				return out, e
			}
			if e = writeStackable(ctx, tx, to.owner, dst.Space, dst.Slot, a.Template, a.Quantity); e != nil {
				return out, e
			}
			if e = writeStackable(ctx, tx, from.owner, src.Space, src.Slot, b.Template, b.Quantity); e != nil {
				return out, e
			}
			out.Amount = 0 // 整叠互换,native 以 0 表示"没有净移动数量"
		} else {
			if b.Quantity > limit {
				return out, fmt.Errorf("vault destination stack violates the PVF limit")
			}
			room := limit - b.Quantity
			if moved > room {
				moved = room
			}
			if moved == 0 {
				return out, fmt.Errorf("vault destination stack is full")
			}
			remaining := a.Quantity - moved
			if remaining == 0 {
				if e = clearSpaceSlot(ctx, tx, from.owner, src.Space, src.Slot); e != nil {
					return out, e
				}
			} else if e = writeStackable(ctx, tx, from.owner, src.Space, src.Slot, a.Template, remaining); e != nil {
				return out, e
			}
			total := moved
			if bp {
				total += b.Quantity
			}
			if e = writeStackable(ctx, tx, to.owner, dst.Space, dst.Slot, a.Template, total); e != nil {
				return out, e
			}
			out.Amount = moved
		}
	}
	// Hydrate the exact post-transaction gear records before emitting NOTI14.
	// Stacks remain in their existing separate tables; equipment never gets rebuilt.
	for j, ep := range []VaultEndpoint{src, dst} {
		owner := [2]int64{from.owner, to.owner}[j]
		item, present, readErr := spaceItemAt(ctx, tx, owner, ep.Space, ep.Slot)
		if readErr != nil {
			return out, readErr
		}
		if present && item.ID != 0 {
			all, err := inventoryItems(ctx, tx, owner)
			if err != nil {
				return out, err
			}
			found := false
			for _, full := range all {
				if full.ID == item.ID && full.Space == ep.Space && full.Slot == ep.Slot {
					item = full
					found = true
					break
				}
			}
			if !found {
				return out, fmt.Errorf("vault record state mismatch")
			}
		}

		out.Rows[j], out.Present[j] = item, present
		out.Endpoints[j] = VaultEndpoint{Space: ep.Space, Slot: ep.Slot}
	}
	return out, tx.Commit()
}
