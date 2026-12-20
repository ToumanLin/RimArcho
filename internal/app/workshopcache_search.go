package app

import "strings"

// SearchCachedWorkshopHistory filters one verified index, never a live page.
// Offsets count matches, including repeated entries with the same manifest.
func (a *App) SearchCachedWorkshopHistory(id, search string, offset uint32) (WorkshopHistoryPage, bool) {
	p, ok := a.historyCache(id).read()
	if !ok {
		return WorkshopHistoryPage{}, false
	}
	q := strings.ToLower(search)
	matches := p.Rows[:0]
	for _, r := range p.Rows {
		if strings.Contains(r.Manifest, q) || strings.Contains(strings.ToLower(r.Notes), q) {
			matches = append(matches, r)
		}
	}
	p.Rows, p.Total = matches, uint32(len(matches))
	page, err := historySlice(p, offset)
	return page, err == nil
}
