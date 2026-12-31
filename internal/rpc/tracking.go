package rpc

import "context"

// Session methods with a true value finalize successful writes in their transaction.
var sessionMethods = map[string]bool{
	"task.add": true, "task.edit": true, "task.move": true, "task.delete": true,
	"check.batch": true, "check.add": true, "check.edit": true, "check.delete": true, "check.list": false,
	"dependency.add": true, "dependency.remove": true, "dependency.list": false,
	"requirement.add": true, "requirement.edit": true, "requirement.delete": true, "requirement.list": false,
	"criterion.map": true, "criterion.add": true, "criterion.edit": true, "criterion.delete": true, "criterion.list": false,
	"example.add": true, "example.edit": true, "example.delete": true, "example.list": false,
	"checkpoint.patch": true, "checkpoint.set": true, "checkpoint.show": false,
	"session.pause": true, "session.resume": true, "session.review": true, "session.finish": true,
	"comment.add":  true,
	"decision.add": true,
	"plan.preview": false, "plan.wait": false, "plan.export": false, "plan.import": true, "plan.reject": true, "plan.approve": true,
	"plan.edit":     true,
	"plan.validate": false,
	"plan.show":     false,
	"plan.draft":    true, "plan.discard": true,
	"step.start": true, "step.finish": true,
	"session.export": false, "session.history": false, "session.status": false, "session.stats": false, "session.next": false, "session.context": false, "session.verify": true,
	"task.list": false, "task.show": false, "task.start": true, "task.block": true, "task.done": true,
	"task.reopen": true, "task.unblock": true, "task.handoff": true, "task.check": true, "task.review": true,
	"correction.add": true, "correction.check": true,
	"usage.add": true, "usage.summary": false, "usage.list": false,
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
