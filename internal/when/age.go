package when

import (
	"fmt"
	"time"
)

// Age says roughly how old something from that day is.
func Age(day string, now time.Time) string {
	since, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return ""
	}
	days := int(now.Sub(since).Hours() / 24)
	switch {
	case days <= 0:
		return "today"
	case days == 1:
		return "yesterday"
	case days < 14:
		return fmt.Sprintf("%d days old", days)
	case days < 60:
		return fmt.Sprintf("%d weeks old", days/7)
	case days < 730:
		return fmt.Sprintf("%d months old", days/30)
	}
	return fmt.Sprintf("%d years old", days/365)
}
