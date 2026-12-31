package catalog

import "fmt"

// InventoryTicket identifies the action, independent of translated display
// names. Some event tickets labelled "(1阶段)" actually have a generic action.
func InventoryTicket(def Item) bool {
	action := section(def.Source.Cells, "[action type]")
	return def.Stackable && def.Kind == "[etc]" && len(action) == 1 &&
		action[0].Type == 6 && action[0].Text == "[upgrade inventory]"
}

// CheckInventoryTicket applies the use conditions from the stackable script.
// [need material] on these shop items is their exchange price, not a second
// charge when using the purchased ticket.
func CheckInventoryTicket(def Item, level, growth byte, job string) error {
	if int32(level) < def.MinimumLevel {
		return fmt.Errorf("使用此物品栏扩展券需要达到%d级", def.MinimumLevel)
	}
	for tag, allowed := range map[string][]string{
		"[usable job]":          {"[all]", job},
		"[action usable place]": {"[village]", "[seria room]"},
	} {
		values := section(def.Source.Cells, tag)
		matched := len(values) == 0
		for _, v := range values {
			for _, text := range allowed {
				if v.Type == 6 && v.Text == text {
					matched = true
				}
			}
		}
		if !matched {
			return fmt.Errorf("当前职业或区域不能使用此物品栏扩展券")
		}
	}
	branches := section(def.Source.Cells, "[possible job and grow type]")
	if len(branches) > 0 {
		for i := 0; i+1 < len(branches); i += 2 {
			if branches[i].Type == 6 && branches[i].Text == job &&
				branches[i+1].Type == 0 && int64(branches[i+1].Value) == int64(growth) {
				return nil
			}
		}
		return fmt.Errorf("当前转职不能使用此物品栏扩展券")
	}
	return nil
}
