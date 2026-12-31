package gamewire

import (
	"encoding/binary"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// ActiveEvents565 builds the 56.5.15.0 NOTI108 (category 0, op 108) active
// event list body. Layout mirrors the CN 115 managed server's
// ActiveEventsCn115.BuildDetailed for plain entries:
//
//	u16 count
//	  per entry: u16 id, u32 color, bytes start(u32 len=0), bytes end(u32 len=0), u8 hasDetails=0
//	u8 0 terminator, then zero padding to a 4-byte boundary.
//
// The official client uses this list to decide which event-gated channels are
// open (ENABLE_CHANNEL_TAB_EVENT_ID / cs_channeldetails [open event]); without
// it the legion and raid channel tabs are greyed out.
func ActiveEvents565(ids []uint16) ([]byte, error) {
	return CalendarEvents565(ids, nil)
}

// CalendarEntry565 adds the CN activity calendar metadata to an N108 switch.
// Dates are Unix seconds, unlike the local wall clock dates in script text.
type CalendarEntry565 struct {
	Title, Window string
	Category      byte
	Start, End    uint32
}

func CalendarEvents565(ids []uint16, entries map[uint16]CalendarEntry565) ([]byte, error) {
	if len(ids) > 65535 {
		return nil, fmt.Errorf("active events: too many ids (%d)", len(ids))
	}
	seen := make(map[uint16]bool, len(ids))
	uniq := make([]uint16, 0, len(ids))
	for _, id := range ids {
		if id == 0 || id > 10999 {
			return nil, fmt.Errorf("active events: invalid event id %d", id)
		}
		if seen[id] {
			return nil, fmt.Errorf("active events: duplicate event id %d", id)
		}
		seen[id] = true
		uniq = append(uniq, id)
	}
	sort.Slice(uniq, func(i, j int) bool { return uniq[i] < uniq[j] })
	for id := range entries {
		if !seen[id] {
			return nil, fmt.Errorf("calendar entry without event %d", id)
		}
	}
	body := make([]byte, 0, 2+len(uniq)*15+8)
	put := func(p []byte) {
		body = binary.LittleEndian.AppendUint32(body, uint32(len(p)))
		body = append(body, p...)
	}
	body = binary.LittleEndian.AppendUint16(body, uint16(len(uniq)))
	for _, id := range uniq {
		body = binary.LittleEndian.AppendUint16(body, id)
		body = binary.LittleEndian.AppendUint32(body, 0) // color
		body = binary.LittleEndian.AppendUint32(body, 0) // start message length
		body = binary.LittleEndian.AppendUint32(body, 0) // end message length
		d, ok := entries[id]
		if !ok {
			body = append(body, 0)
			continue
		}
		if d.Start >= d.End || d.Category < 1 || d.Category > 4 || d.Title == "" || len([]rune(d.Title)) > 32 ||
			strings.IndexFunc(d.Title+d.Window, unicode.IsControl) >= 0 || len(d.Window) > 240 {
			return nil, fmt.Errorf("invalid calendar entry %d", id)
		}
		title, err := simplifiedchinese.GBK.NewEncoder().String(d.Title)
		if err != nil {
			return nil, err
		}
		window, err := simplifiedchinese.GBK.NewEncoder().String(d.Window)
		if err != nil {
			return nil, err
		}
		body = append(body, 1, 2, d.Category) // details, visible kind, category
		put([]byte(title))
		put(nil) // description
		put(nil) // url
		body = binary.LittleEndian.AppendUint32(body, d.Start)
		body = binary.LittleEndian.AppendUint32(body, d.End)
		put([]byte(window))
		put(nil)               // parameters
		body = append(body, 1) // calendar
	}
	body = append(body, 0) // terminator
	for len(body)%4 != 0 {
		body = append(body, 0)
	}
	return body, nil
}
