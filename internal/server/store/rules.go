package store

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func listRules(def plan.Definition, task int64, kind string) []rpc.ScopedRule {
	rules := []rpc.ScopedRule{}
	collect := func(sections []plan.Section, taskID int64) {
		for _, s := range sections {
			if number, ok := strings.CutPrefix(s.Title, kind+" "); ok {
				id, _ := strconv.ParseInt(number, 10, 64)
				rules = append(rules, rpc.ScopedRule{TaskID: taskID, Rule: rpc.Rule{ID: id, Text: s.Body}})
			}
		}
	}
	collect(def.Shared, 0)
	for _, t := range def.Tasks {
		if task == 0 || task == t.ID {
			collect(t.Sections, t.ID)
		}
	}
	return rules
}

func changeRule(ctx context.Context, tx *sql.Tx, method string, p rpc.PlanEdit, def *plan.Definition) (rpc.EditResult, error) {
	kind := "Requirement"
	result := rpc.EditResult{TaskID: p.TaskID, RequirementID: p.RequirementID}
	id := p.RequirementID
	if strings.HasPrefix(method, "criterion.") {
		kind = "Criterion"
		result.CriterionID = p.CriterionID
		id = p.CriterionID
	}
	if strings.HasSuffix(method, ".add") {
		sections := &def.Shared
		if p.TaskID != 0 {
			index := slices.IndexFunc(def.Tasks, func(task plan.Task) bool { return task.ID == p.TaskID })
			if index < 0 {
				return result, rpc.ErrTaskNotFound
			}
			sections = &def.Tasks[index].Sections
		}
		id, err := nextRuleID(ctx, tx, p.SessionID, kind)
		if err != nil {
			return result, err
		}
		if kind == "Criterion" {
			result.CriterionID = id
		} else {
			result.RequirementID = id
		}
		*sections = append(*sections, plan.Section{Title: fmt.Sprintf("%s %d", kind, id), Body: normalizeBody(*p.Text)})
		return result, nil
	}
	title := fmt.Sprintf("%s %d", kind, id)
	replace := func(sections *[]plan.Section) bool {
		index := slices.IndexFunc(*sections, func(s plan.Section) bool { return s.Title == title })
		if index < 0 {
			return false
		}
		if p.Text == nil {
			*sections = slices.Delete(*sections, index, index+1)
			if len(*sections) == 0 {
				*sections = nil
			}
		} else {
			(*sections)[index].Body = normalizeBody(*p.Text)
		}
		return true
	}
	if replace(&def.Shared) {
		return result, nil
	}
	for i := range def.Tasks {
		if replace(&def.Tasks[i].Sections) {
			result.TaskID = def.Tasks[i].ID
			return result, nil
		}
	}
	if kind == "Criterion" {
		return result, rpc.ErrCriterionNotFound
	}
	return result, rpc.ErrRequirementNotFound
}

// Derive the high-water mark from all saved revisions, including plans
// imported before the editor was added and sections since deleted.
func nextRuleID(ctx context.Context, tx *sql.Tx, session, kind string) (int64, error) {
	var maxID int64
	err := tx.QueryRowContext(ctx, `WITH sections(title) AS (
 SELECT json_extract(s.value,'$.Title') FROM plans p,json_each(p.definition,'$.Shared') s WHERE session_id=?1
 UNION ALL
 SELECT json_extract(s.value,'$.Title') FROM plans p,json_each(p.definition,'$.Tasks') t,json_each(t.value,'$.Sections') s WHERE session_id=?1
 )
 SELECT coalesce(max(CAST(substr(title,length(?2)+1) AS INTEGER)),0) FROM sections WHERE title LIKE ?2||'%'`, session, kind+" ").Scan(&maxID)
	if err != nil {
		return 0, err
	}
	if maxID == math.MaxInt64 {
		return 0, rpc.ErrInvalidPlan
	}
	return maxID + 1, nil
}
