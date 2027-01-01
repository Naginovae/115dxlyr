package catalog

import (
	"fmt"
)

// SelectionProfessionJob resolves the server-selected profession through the
// current authenticated resource list, not a client-supplied selection tab.
func (c *UpgradeTicketCatalog) SelectionProfessionJob(profession byte) (string, error) {
	if c == nil || c.archive == nil {
		return "", fmt.Errorf("missing character source")
	}
	cells, e := c.archive.Tokens("list/character.lst")
	if e != nil {
		return "", e
	}
	paths, e := IndexedPaths(cells)
	if e != nil {
		return "", e
	}
	path, ok := paths[uint32(profession)]
	if !ok {
		return "", fmt.Errorf("unknown profession %d", profession)
	}
	s, e := ReadScript(c.archive, path)
	if e != nil {
		return "", e
	}
	job := section(s.Cells, "[job]")
	if len(job) != 1 || job[0].Type != 6 || job[0].Text == "" {
		return "", fmt.Errorf("missing profession source job")
	}
	return job[0].Text, nil
}
