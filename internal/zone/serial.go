package zone

import "time"

// NextSerial returns the serial number for a save at time now, in the
// customary YYYYMMDDnn form.
//
// The result is always greater than current, because CoreDNS reloads a zone
// only when the serial changes and secondary servers only when it grows.
// After 99 saves in one day the number simply continues into the next day's
// range (2026122199 → 2026122200), and it keeps counting from there until
// the calendar catches up.
func NextSerial(current uint32, now time.Time) uint32 {
	year, month, day := now.Date()
	// Fits in uint32 until the year 4294.
	first := uint32((year*10000+int(month)*100+day)*100 + 1)
	if current >= first {
		return current + 1
	}
	return first
}
