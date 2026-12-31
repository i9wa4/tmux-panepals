package adapter

import "time"

// HeartbeatCadence belongs to the resident adapter and retains only clock state.
type HeartbeatCadence struct {
	interval time.Duration
	next     time.Time
}

// Due returns at most one occurrence. A busy collector coalesces elapsed
// intervals. An interval change schedules from the observation of the edit.
func (c *HeartbeatCadence) Due(now time.Time, interval time.Duration, busy bool) time.Time {
	if interval <= 0 {
		*c = HeartbeatCadence{}
		return time.Time{}
	}
	if c.interval != interval {
		c.interval, c.next = interval, now.Add(interval)
	}
	if busy || now.Before(c.next) {
		return time.Time{}
	}
	due := c.next
	c.next = now.Add(interval)
	return due
}
