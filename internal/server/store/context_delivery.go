package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/volkovku/wip/internal/rpc"
)

func (w workflow) contextDelivery(ctx context.Context, tx *sql.Tx, view *rpc.ContextView) error {
	if len(w.delivery) == 0 {
		return nil
	}
	d := &rpc.ContextDelivery{Revision: w.view.Revision, ReviewID: w.reviewEvent, Destination: w.review.Delivery}
	view.Delivery = d
	view.Omitted = map[string]int{}
	for i, item := range []*rpc.ContextDeliveryTask{&d.Apply, &d.Testing} {
		task := w.delivery[i]
		item.TaskID = task.TaskID
		item.Summary = task.Summary
		item.Status = task.Status
		item.Previous = []rpc.ContextAttempt{}
		if task.Delivery.StepID == 0 {
			continue
		}
		item.Attempt = &rpc.ContextAttempt{StepID: task.Delivery.StepID, Actor: task.Delivery.Actor, Outcome: task.Delivery.Outcome}
		omitted, err := w.priorDeliveryAttempts(ctx, tx, item)
		if err != nil {
			return err
		}
		if omitted > 0 {
			view.Omitted[deliveryPrefix(i)+".previous"] = omitted
		}
	}
	if view.Fits() && len(view.Omitted) == 0 {
		return nil
	}
	full := *d
	d.Destination = ""
	view.Omitted["destination"] = 1
	for i, item := range []*rpc.ContextDeliveryTask{&d.Apply, &d.Testing} {
		key := deliveryPrefix(i)
		if item.Attempt != nil {
			view.Omitted[key+".attempt"] = 1
		}
		item.Attempt = nil
		view.Omitted[key+".previous"] += len(item.Previous)
		item.Previous = nil
		view.FollowUp = append(view.FollowUp, fmt.Sprintf("wip session-history %d --session-id %s --json", item.TaskID, w.view.SessionID))
	}
	view.FollowUp = append(view.FollowUp, fmt.Sprintf("wip task-list --session-id %s --json", w.view.SessionID))
	fitField(view, "apply.attempt", &d.Apply.Attempt, full.Apply.Attempt)
	fitField(view, "testing.attempt", &d.Testing.Attempt, full.Testing.Attempt)
	fitField(view, "destination", &d.Destination, full.Destination)
	fitPrefix(view, "apply.previous", &d.Apply.Previous, full.Apply.Previous)
	fitPrefix(view, "testing.previous", &d.Testing.Previous, full.Testing.Previous)
	return nil
}

func deliveryPrefix(index int) string {
	if index == 0 {
		return "apply"
	}
	return "testing"
}

func (w workflow) priorDeliveryAttempts(ctx context.Context, tx *sql.Tx, item *rpc.ContextDeliveryTask) (int, error) {
	// At least 32 encoded bytes per attempt, even before actor and outcome.
	rows, err := tx.QueryContext(ctx, `SELECT s.step_id,e.actor_id,s.outcome,count(*) OVER ()
 FROM steps s JOIN events e ON e.step_id=s.step_id AND e.kind='step-started'
 WHERE s.session_id=? AND s.task_id=? AND s.step_id<? ORDER BY s.step_id DESC LIMIT 512`, w.view.SessionID, item.TaskID, item.Attempt.StepID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var total int
	for rows.Next() {
		var a rpc.ContextAttempt
		if err := rows.Scan(&a.StepID, &a.Actor, &a.Outcome, &total); err != nil {
			return 0, err
		}
		item.Previous = append(item.Previous, a)
	}
	return total - len(item.Previous), rows.Err()
}
