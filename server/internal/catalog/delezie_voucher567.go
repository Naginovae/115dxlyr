package catalog

// Old event vouchers advertise a dedicated Delezie upgrade action. The
// current mode5 native table charges its actual new material, not this legacy
// voucher. Never allow its [waste] classification to consume it as medicine.
func (c *UpgradeTicketCatalog) IsDelezieUpgradeVoucher567(id uint32) bool {
	if id == 490043205 {
		return true
	} // exact real retained legacy ticket, fail closed even without a cache
	if c == nil {
		return false
	}
	s, e := c.StackableScript(id)
	if e != nil {
		return false
	}
	v := section(s.Cells, "[action type]")
	return len(v) > 0 && v[0].Text == "[delezie upgrade]"
}
