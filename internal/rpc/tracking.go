package rpc

import "context"

// Session methods with a true value finalize successful writes in their transaction.
var sessionMethods = map[string]bool{
	"session.pause": true, "session.resume": true, "session.review": true, "session.finish": true,
	"comment.add":  true,
	"decision.add": true,
	"plan.preview": false, "plan.export": false, "plan.import": true, "plan.reject": true, "plan.approve": true,
	"step.start": true, "step.finish": true,
	"session.history": false, "session.status": false, "session.next": false, "session.verify": true,
	"task.list": false, "task.show": false, "task.start": true, "task.block": true, "task.done": true,
	"task.unblock": true, "task.handoff": true, "task.check": true,
}

type invocationKey struct{}

// InvocationID links a transition to the dispatcher record without changing its wire parameters.
func InvocationID(ctx context.Context) int64 {
	id, _ := ctx.Value(invocationKey{}).(int64)
	return id
}

type stepKey struct{}

func InvocationStep(ctx context.Context) *int64 {
	step, _ := ctx.Value(stepKey{}).(*int64)
	return step
}
