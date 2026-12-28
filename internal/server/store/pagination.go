package store

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
)

// HistoryPage selects a window within one filtered history. Older and Newer
// exclude the linked record. At includes the target of an event's call link.
type HistoryPage struct {
	Size             int
	Number           int64
	Older, Newer, At int64
}

type PageInfo struct {
	Size, First, Last, Total int
	Previous, Next, Top      int64
}

// Input is in increasing ID order, as returned by the shared history queries.
// The links use boundary IDs so insertions ahead of a page cannot move it.
func pageRows[T any](items []T, id func(T) int64, page HistoryPage, info *PageInfo) []T {
	if page.Size == 0 {
		return items
	}
	total := len(items)
	info.Total = total
	info.Size = page.Size
	if total == 0 {
		return items
	}
	search := func(anchor int64) (int, bool) {
		return slices.BinarySearchFunc(items, anchor, func(item T, target int64) int { return cmp.Compare(id(item), target) })
	}
	low, high := 0, total
	switch {
	case page.Older > 0:
		high, _ = search(page.Older)
	case page.Newer > 0:
		var found bool
		low, found = search(page.Newer)
		if found {
			low++
		}
		high = min(total, low+page.Size)
	case page.At > 0:
		var found bool
		high, found = search(page.At)
		if found {
			high++
		}
	case page.Number > 1:
		// Clamp the page index before multiplication to avoid integer overflow.
		high -= int(min(page.Number-1, int64((total-1)/page.Size))) * page.Size
	}
	if high <= low {
		low, high = 0, total
	}
	low = max(low, high-page.Size)
	info.First, info.Last = total-high+1, total-low
	info.Top = id(items[high-1])
	if high < total {
		info.Previous = info.Top
	}
	if low > 0 {
		info.Next = id(items[low])
	}
	visible := items[low:high]
	slices.Reverse(visible)
	return visible
}

// Load only IDs until we know which event details (including potentially
// large reports) are visible. Both reads use the session's transaction.
func (s *Session) readEventPage(ctx context.Context, tx *sql.Tx, page HistoryPage) error {
	id := s.Status.SessionID
	if page.Size == 0 {
		var err error
		s.Events, err = readEvents(ctx, tx, id, s.Filter)
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT event_id FROM events WHERE session_id=? AND (? IS NULL OR task_id=?) ORDER BY event_id`, id, s.Filter, s.Filter)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var n int64
		if err := rows.Scan(&n); err != nil {
			return err
		}
		ids = append(ids, n)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	visible := pageRows(ids, func(n int64) int64 { return n }, page, &s.Page)
	if len(visible) == 0 {
		return nil
	}
	s.Events, err = readEventRange(ctx, tx, id, s.Filter, false, visible[len(visible)-1], visible[0])
	slices.Reverse(s.Events)
	return err
}
