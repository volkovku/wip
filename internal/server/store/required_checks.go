package store

import (
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func checkScope(def *plan.Definition, taskID int64) (*[]plan.Section, error) {
	if taskID == 0 {
		return &def.Shared, nil
	}
	for i := range def.Tasks {
		if def.Tasks[i].ID == taskID {
			return &def.Tasks[i].Sections, nil
		}
	}
	return nil, rpc.ErrTaskNotFound
}
