package store

import (
	"context"
	"database/sql"
	"math"
	"slices"
	"strings"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func listExamples(def plan.Definition, taskID int64) []rpc.Rule {
	for _, task := range def.Tasks {
		if task.ID == taskID {
			for _, section := range task.Sections {
				if section.Title == "Examples" {
					return section.Examples
				}
			}
		}
	}
	return []rpc.Rule{}
}

func addExample(ctx context.Context, tx *sql.Tx, p rpc.PlanEdit, def *plan.Definition) (rpc.EditResult, error) {
	index := slices.IndexFunc(def.Tasks, func(task plan.Task) bool { return task.ID == p.TaskID })
	if index < 0 {
		return rpc.EditResult{}, rpc.ErrTaskNotFound
	}
	last, err := lastExampleID(ctx, tx, p.SessionID)
	if err != nil {
		return rpc.EditResult{}, err
	}
	if last == math.MaxInt64 {
		return rpc.EditResult{}, rpc.ErrInvalidPlan
	}
	sections := &def.Tasks[index].Sections
	pos := slices.IndexFunc(*sections, func(s plan.Section) bool { return s.Title == "Examples" })
	if pos < 0 {
		pos = len(*sections)
		*sections = append(*sections, plan.Section{Title: "Examples"})
	}
	section := &(*sections)[pos]
	section.Freeform = false
	entry := rpc.Rule{ID: last + 1, Text: strings.ReplaceAll(*p.Text, "\r\n", "\n")}
	section.Examples = append(section.Examples, entry)
	return rpc.EditResult{TaskID: p.TaskID, ExampleID: entry.ID}, nil
}

const exampleSections = `WITH sections(task_id, section) AS (
 SELECT json_extract(t.value,'$.ID'),s.value
 FROM plans p,json_each(p.definition,'$.Tasks') t,json_each(t.value,'$.Sections') s
 WHERE p.session_id=? AND json_extract(s.value,'$.Title')='Examples'
), legacy AS (
 SELECT DISTINCT task_id FROM sections WHERE json_type(section,'$.Examples') IS NULL
)`

func lastExampleID(ctx context.Context, tx *sql.Tx, session string) (int64, error) {
	var last int64
	err := tx.QueryRowContext(ctx, exampleSections+`SELECT max(
 (SELECT count(*) FROM legacy),
 (SELECT coalesce(max(json_extract(e.value,'$.id')),0) FROM sections,json_each(section,'$.Examples') e)
 )`, session).Scan(&last)
	return last, err
}

// Old revisions stored only a section body. Reserve one ID per old task in
// task ID order, independent of the order of tasks in any single revision.
func restoreExamples(ctx context.Context, tx *sql.Tx, session string, def plan.Definition) error {
	var legacy map[int64]int64
	for _, task := range def.Tasks {
		for i := range task.Sections {
			section := &task.Sections[i]
			if section.Title != "Examples" || section.Examples != nil {
				continue
			}
			if legacy == nil {
				rows, err := tx.QueryContext(ctx, exampleSections+"SELECT task_id FROM legacy ORDER BY task_id", session)
				if err != nil {
					return err
				}
				defer rows.Close()
				legacy = make(map[int64]int64)
				for rows.Next() {
					var taskID int64
					if err := rows.Scan(&taskID); err != nil {
						return err
					}
					legacy[taskID] = int64(len(legacy)) + 1
				}
				if err := rows.Err(); err != nil {
					return err
				}
			}
			section.Examples = []rpc.Rule{{ID: legacy[task.ID], Text: section.Body}}
			section.Body = ""
			section.Freeform = true
		}
	}
	return nil
}

// Match unchanged entries in occurrence order, including repeated text.
func assignExampleIDs(ctx context.Context, tx *sql.Tx, session string, previous, def plan.Definition) error {
	if err := restoreExamples(ctx, tx, session, previous); err != nil {
		return err
	}
	type key struct {
		task int64
		text string
	}
	prior := make(map[key][]int64)
	for _, task := range previous.Tasks {
		for _, section := range task.Sections {
			for _, entry := range section.Examples {
				k := key{task.ID, entry.Text}
				prior[k] = append(prior[k], entry.ID)
			}
		}
	}
	var last int64
	for _, task := range def.Tasks {
		for _, section := range task.Sections {
			for i := range section.Examples {
				entry := &section.Examples[i]
				k := key{task.ID, entry.Text}
				if ids := prior[k]; len(ids) != 0 {
					entry.ID = ids[0]
					prior[k] = ids[1:]
					continue
				}
				if last == 0 {
					var err error
					last, err = lastExampleID(ctx, tx, session)
					if err != nil {
						return err
					}
				}
				if last == math.MaxInt64 {
					return rpc.ErrInvalidPlan
				}
				last++
				entry.ID = last
			}
		}
	}
	return nil
}

func changeExample(p rpc.PlanEdit, def plan.Definition) (rpc.EditResult, error) {
	for i := range def.Tasks {
		task := &def.Tasks[i]
		for j := range task.Sections {
			section := &task.Sections[j]
			index := slices.IndexFunc(section.Examples, func(item rpc.Rule) bool { return item.ID == p.ExampleID })
			if index < 0 {
				continue
			}
			section.Freeform = false
			if p.Text != nil {
				section.Examples[index].Text = strings.ReplaceAll(*p.Text, "\r\n", "\n")
			} else {
				section.Examples = slices.Delete(section.Examples, index, index+1)
				if len(section.Examples) == 0 {
					task.Sections = slices.Delete(task.Sections, j, j+1)
					if len(task.Sections) == 0 {
						task.Sections = nil
					}
				}
			}
			return rpc.EditResult{TaskID: task.ID, ExampleID: p.ExampleID}, nil
		}
	}
	return rpc.EditResult{}, rpc.ErrExampleNotFound
}
