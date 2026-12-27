package store

import (
	"database/sql"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func AddDecision(db *sql.DB, now func() time.Time) rpc.NoteWriter {
	return addNote(db, now, "decision-add", "decision-added")
}
