package plan

import (
	"fmt"
	"time"
)

// TaskProgress is live dashboard metadata. It is never part of a plan definition.
type TaskProgress struct {
	State string
	Text  string
	Since *int64 // Effective start in Unix milliseconds, including earlier work.
}

func Progress(state string, recorded bool, elapsed int64, running bool, now time.Time) *TaskProgress {
	p := &TaskProgress{State: state, Text: state}
	switch state {
	case "active":
		p.Text = "Active"
	case "closed":
		p.Text = "Closed"
	case "open":
		p.Text = "Open"
	case "blocked":
		p.Text = "Blocked"
	}
	if !recorded {
		return p
	}
	duration := Duration(elapsed, running, now)
	p.Since = duration.Since
	p.Text += " · " + duration.Text
	return p
}

type WorkTime struct {
	Text  string
	Since *int64
}

func Duration(elapsed int64, running bool, now time.Time) WorkTime {
	var p WorkTime
	if running {
		since := (now.UnixMicro() - elapsed) / 1000
		p.Since = &since
	}
	seconds := elapsed / 1e6
	switch {
	case seconds >= 3600:
		p.Text = fmt.Sprintf("%dh %02dm %02ds", seconds/3600, seconds/60%60, seconds%60)
	case seconds >= 60:
		p.Text = fmt.Sprintf("%dm %02ds", seconds/60, seconds%60)
	default:
		p.Text = fmt.Sprintf("%ds", seconds)
	}
	return p
}
