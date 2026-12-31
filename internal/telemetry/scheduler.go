package telemetry

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/model"
)

type scheduleSpec struct {
	Enabled bool   `json:"enabled"`
	Start   string `json:"start"`
	End     string `json:"end"`
	Days    string `json:"days"` // daily | weekdays | weekends
}

func parseHHMM(s string) (int, bool) {
	hhStr, mmStr, ok := strings.Cut(strings.TrimSpace(s), ":")
	if !ok {
		return 0, false
	}
	hh, err1 := strconv.Atoi(hhStr)
	mm, err2 := strconv.Atoi(mmStr)
	if err1 != nil || err2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
		return 0, false
	}
	return hh*60 + mm, true
}

func dayMatches(days string, wd time.Weekday) bool {
	switch strings.ToLower(strings.TrimSpace(days)) {
	case "weekdays":
		return wd >= time.Monday && wd <= time.Friday
	case "weekends":
		return wd == time.Saturday || wd == time.Sunday
	default:
		return true
	}
}

// IsInQuietWindow evaluates whether localNow falls within a device's configured quiet-hours schedule.
// Supports same-day windows (e.g. 09:00-17:00) and overnight wrap-around windows (e.g. 23:00-07:00).
func IsInQuietWindow(scheduleJSON string, localNow time.Time) (active bool, enabled bool) {
	if strings.TrimSpace(scheduleJSON) == "" {
		return false, false
	}
	var spec scheduleSpec
	if err := json.Unmarshal([]byte(scheduleJSON), &spec); err != nil || !spec.Enabled {
		return false, false
	}
	startMin, ok1 := parseHHMM(spec.Start)
	endMin, ok2 := parseHHMM(spec.End)
	if !ok1 || !ok2 || startMin == endMin {
		return false, false
	}
	curMin := localNow.Hour()*60 + localNow.Minute()
	if startMin < endMin {
		// Same-day window
		if !dayMatches(spec.Days, localNow.Weekday()) {
			return false, true
		}
		return curMin >= startMin && curMin < endMin, true
	}
	// Overnight wrap-around window (e.g. 23:00 -> 07:00)
	if curMin >= startMin {
		return dayMatches(spec.Days, localNow.Weekday()), true
	}
	if curMin < endMin {
		prevDay := (localNow.Weekday() + 6) % 7
		return dayMatches(spec.Days, prevDay), true
	}
	return false, true
}

// EffectiveDevicePaused combines manual pause, active quiet-hours schedule, and daily traffic quota.
func EffectiveDevicePaused(ctrl model.DeviceControlPolicy, todayBytes uint64, localNow time.Time) (shouldPause bool, reason string) {
	if ctrl.Paused {
		return true, "Paused manually by operator"
	}
	if inQuiet, _ := IsInQuietWindow(ctrl.ScheduleJSON, localNow); inQuiet {
		return true, "Paused by scheduled quiet-hours window"
	}
	if ctrl.DailyQuotaMB > 0 {
		limitBytes := uint64(ctrl.DailyQuotaMB) * 1024 * 1024
		if todayBytes >= limitBytes {
			return true, fmt.Sprintf("Daily quota reached (%d MB >= %d MB)", todayBytes/(1024*1024), ctrl.DailyQuotaMB)
		}
	}
	return false, ""
}
