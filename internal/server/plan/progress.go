package plan

import (
	"github.com/volkovku/wip/internal/rpc"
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
	p.Text = rpc.FormatWork(elapsed)
	return p
}
