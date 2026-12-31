package store

import (
	"context"
	"database/sql"

	"github.com/volkovku/wip/internal/rpc"
)

// Keep the four disjoint scopes separate. A retrospective read after finish
// belongs to their intersection exactly once. Aggregate in SQLite so there
// is no invocation timeline in the report or in the server's working set.
func readStatsCommands(ctx context.Context, tx *sql.Tx, params rpc.StatsParams) (rpc.StatsCommands, error) {
	var result rpc.StatsCommands
	rows, err := tx.QueryContext(ctx, `
 SELECT retrospective+2*after_finish,command,outcome,count(*),
        sum(CASE WHEN origin='server' THEN coalesce(duration_ms,0) ELSE 0 END),
        sum(CASE WHEN origin='client' THEN coalesce(duration_ms,0) ELSE 0 END),
        sum(coalesce(response_bytes,0)),count(*)-count(duration_ms),count(*)-count(response_bytes)
 FROM command_invocations
 WHERE session_id=?1 AND (?2=0 OR invocation_id<?2)
 GROUP BY 1,command,outcome ORDER BY 1,command,outcome`, params.SessionID, params.Before)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	result.Groups = []rpc.StatsCommand{}
	for _, name := range rpc.StatsScopes {
		result.Scopes = append(result.Scopes, rpc.StatsCommand{Scope: name})
	}
	for rows.Next() {
		var index int
		var group rpc.StatsCommand
		if err := rows.Scan(&index, &group.Command, &group.Outcome, &group.Count, &group.ServerMS, &group.ClientMS, &group.ResponseBytes, &group.UnknownDuration, &group.UnknownBytes); err != nil {
			return result, err
		}
		scope := &result.Scopes[index]
		group.Scope = scope.Scope
		scope.Count += group.Count
		scope.ServerMS += group.ServerMS
		scope.ClientMS += group.ClientMS
		scope.ResponseBytes += group.ResponseBytes
		scope.UnknownDuration += group.UnknownDuration
		scope.UnknownBytes += group.UnknownBytes
		result.Total++
		if len(result.Groups) < rpc.StatsCommandLimit {
			result.Groups = append(result.Groups, group)
		}
	}
	result.Omitted = result.Total - len(result.Groups)
	return result, rows.Err()
}
