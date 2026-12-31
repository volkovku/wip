package rpc

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

func dispatch(ctx context.Context, body []byte, endpoint string, sessions SessionMethods, stopping *atomic.Bool) (response, bool, int) {
	started := time.Now()
	if sessions.Now != nil {
		started = sessions.Now()
	}
	reply := response{Version: "2.0", ID: json.RawMessage("null")}
	if !utf8.Valid(body) || !json.Valid(body) {
		reply.Error = &Error{CodeParseError, "Parse error"}
		return reply, false, http.StatusOK
	}
	fields := object(body)
	id := fields["id"]
	var method string
	if !matchesString(fields["jsonrpc"], "2.0") || len(id) == 0 || !strings.ContainsRune(`"-0123456789`, rune(id[0])) ||
		json.Unmarshal(fields["method"], &method) != nil || method == "" {
		reply.Error = &Error{CodeInvalidRequest, "Invalid request"}
		return reply, false, http.StatusOK
	}
	reply.ID = id
	params, valid := objectMembers(fields["params"])
	var invocation Invocation
	isWrite, tracked := sessionMethods[method]
	publish := isWrite
	if tracked {
		if method == "step.finish" {
			ctx = context.WithValue(ctx, stepKey{}, positiveID(params["step_id"]))
		}
		invocation, reply.Error = beginQuery(ctx, sessions.TrackQuery, method, params, started)
		if reply.Error != nil {
			return reply, false, http.StatusOK
		}
	}
	if isWrite && invocation.ID != 0 {
		ctx = context.WithValue(ctx, invocationKey{}, invocation.ID)
	}
	if !valid {
		params = nil
	}
	switch method {
	case "task.edit":
		reply.Result, reply.Error = taskEdit(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "task.move":
		reply.Result, reply.Error = taskMove(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "task.delete":
		reply.Result, reply.Error = taskDelete(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "check.batch":
		reply.Result, reply.Error, publish = checkBatch(ctx, params, sessions.RecordCheckBatch, started, id)
	case "check.edit":
		reply.Result, reply.Error = checkEdit(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "check.delete":
		reply.Result, reply.Error = checkDelete(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "check.add":
		reply.Result, reply.Error = checkAdd(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "dependency.add":
		reply.Result, reply.Error = dependencyAdd(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "check.list":
		reply.Result, reply.Error = checkList(ctx, params, sessions.ListPlan)
	case "dependency.list":
		reply.Result, reply.Error = dependencyList(ctx, params, sessions.ListPlan)
	case "dependency.remove":
		reply.Result, reply.Error = dependencyRemove(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "requirement.add":
		reply.Result, reply.Error = requirementAdd(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "requirement.edit":
		reply.Result, reply.Error = requirementEdit(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "requirement.delete":
		reply.Result, reply.Error = requirementDelete(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "requirement.list":
		reply.Result, reply.Error = requirementList(ctx, params, sessions.ListPlan)
	case "criterion.map":
		reply.Result, reply.Error = criterionMap(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "criterion.add":
		reply.Result, reply.Error = criterionAdd(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "criterion.edit":
		reply.Result, reply.Error = criterionEdit(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "criterion.delete":
		reply.Result, reply.Error = criterionDelete(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "criterion.list":
		reply.Result, reply.Error = criterionList(ctx, params, sessions.ListPlan)
	case "example.add":
		reply.Result, reply.Error = exampleAdd(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "example.list":
		reply.Result, reply.Error = exampleList(ctx, params, sessions.ListPlan)
	case "example.edit":
		reply.Result, reply.Error = exampleEdit(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "example.delete":
		reply.Result, reply.Error = exampleDelete(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "task.add":
		reply.Result, reply.Error = taskAdd(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "project.list":
		reply.Result, reply.Error = projectList(ctx, params, sessions)
	case "session.list":
		reply.Result, reply.Error = sessionList(ctx, params, sessions)
	case "server.state", "server.stop":
		if params == nil || len(params) != 0 {
			reply.Error = &Error{CodeInvalidParams, "Invalid params"}
			return reply, false, http.StatusOK
		}
		if method == "server.stop" {
			reply.Result = serverStop()
			if !ResultFits(id, reply.Result) {
				return reply, false, http.StatusRequestEntityTooLarge
			}
			if !stopping.CompareAndSwap(false, true) {
				return reply, false, http.StatusServiceUnavailable
			}
			return reply, true, http.StatusOK
		}
		reply.Result = serverState(endpoint)
	case "decision.add":
		reply.Result, reply.Error = decisionAdd(ctx, params, sessions.AddDecision, started, id)
	case "comment.add":
		reply.Result, reply.Error = commentAdd(ctx, params, sessions.AddComment, started, id)
	case "invocation.report":
		reply.Result, reply.Error = invocationReport(ctx, params, sessions.ReportRejection)
	case "task.list":
		reply.Result, reply.Error = taskList(ctx, params, sessions)
	case "task.show":
		reply.Result, reply.Error = taskShow(ctx, params, sessions)
	case "checkpoint.patch":
		reply.Result, reply.Error = checkpointPatch(ctx, params, sessions.PatchCheckpoint, started, id)
	case "checkpoint.set":
		reply.Result, reply.Error = checkpointSet(ctx, params, sessions.SetCheckpoint, started, id)
	case "checkpoint.show":
		reply.Result, reply.Error = checkpointShow(ctx, params, sessions.ShowCheckpoint)
	case "session.export":
		reply.Result, reply.Error = sessionExport(ctx, params, sessions.Export)
	case "session.history":
		reply.Result, reply.Error = sessionHistory(ctx, params, sessions, invocation.ID)
	case "session.context":
		reply.Result, reply.Error = sessionContext(ctx, params, sessions)
	case "session.next":
		reply.Result, reply.Error = sessionNext(ctx, params, sessions)
	case "usage.summary":
		reply.Result, reply.Error = usageSummary(ctx, params, sessions.UsageSummary)
	case "usage.list":
		reply.Result, reply.Error = usageList(ctx, params, sessions.ListUsage)
	case "usage.add":
		reply.Result, reply.Error = usageAdd(ctx, params, sessions.AddUsage, started, id)
	case "session.verify":
		reply.Result, reply.Error = sessionVerify(ctx, params, sessions.RecordCheck, started, id, invocation.ID)
	case "session.pause":
		reply.Result, reply.Error = sessionPause(ctx, params, sessions.PauseSession, started, id, invocation.ID)
	case "session.resume":
		reply.Result, reply.Error = sessionResume(ctx, params, sessions.ResumeSession, started, id, invocation.ID)
	case "session.review":
		reply.Result, reply.Error = sessionReview(ctx, params, sessions.RecordReview, started, id, invocation.ID)
	case "session.finish":
		reply.Result, reply.Error = sessionFinish(ctx, params, sessions.FinishSession, started, id, invocation.ID)
	case "session.stats":
		reply.Result, reply.Error = sessionStats(ctx, params, sessions.Stats, invocation.ID)
	case "session.status":
		reply.status = true
		reply.Result, reply.Error = sessionStatus(ctx, params, sessions)
	case "step.finish":
		reply.Result, reply.Error = stepFinish(ctx, params, sessions.FinishStep, started, id)
	case "plan.reject":
		reply.Result, reply.Error = planReject(ctx, params, sessions.RejectPlan, started, id)
	case "plan.wait":
		reply.Result, reply.Error = planWait(ctx, params, sessions.WaitPlan)
	case "plan.approve":
		reply.Result, reply.Error = planApprove(ctx, params, sessions.ApprovePlan, started, id)
	case "plan.edit":
		reply.Result, reply.Error = editPlanGoal(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "plan.draft":
		reply.Result, reply.Error = planDraft(ctx, params, sessions.DraftPlan, started, id)
	case "plan.discard":
		reply.Result, reply.Error = planDiscard(ctx, params, sessions.DiscardPlan, started, id)
	case "plan.export":
		reply.Result, reply.Error = planExport(ctx, params, sessions.ReadPlan)
	case "plan.show":
		reply.Result, reply.Error = planShow(ctx, params, sessions.PlanScope)
	case "plan.preview":
		reply.Result, reply.Error = planPreview(ctx, params, sessions.ReadPlan)
	case "plan.import":
		reply.Result, reply.Error = planImport(ctx, params, sessions.ImportPlan, started, id)
	case "plan.validate":
		reply.Result, reply.Error = planValidate(ctx, params, sessions.ValidatePlan)
	case "correction.add":
		reply.Result, reply.Error = addCorrections(ctx, params, sessions.AddCorrections, started, id, invocation.ID)
	case "correction.check":
		reply.Result, reply.Error = checkCorrection(ctx, params, sessions.CheckCorrection, started, id, invocation.ID)
	case "task.review":
		reply.Result, reply.Error = taskReview(ctx, params, sessions.RecordTaskReview, started, id, invocation.ID)
	case "task.check":
		reply.Result, reply.Error = taskCheck(ctx, params, sessions.RecordCheck, started, id, invocation.ID)
	case "task.handoff":
		reply.Result, reply.Error = taskHandoff(ctx, params, sessions.HandoffTask, started, id, invocation.ID)
	case "task.done":
		reply.Result, reply.Error = taskDone(ctx, params, sessions.CompleteTask, started, id, invocation.ID)
	case "task.reopen":
		reply.Result, reply.Error = taskReopen(ctx, params, sessions.ReopenTask, started, id, invocation.ID)
	case "task.block":
		reply.Result, reply.Error = taskBlock(ctx, params, sessions.BlockTask, started, id, invocation.ID)
	case "task.unblock":
		reply.Result, reply.Error = taskUnblock(ctx, params, sessions.UnblockTask, started, id, invocation.ID)
	case "task.start":
		reply.Result, reply.Error = taskStart(ctx, params, sessions.StartTask, started, id, invocation.ID)
	case "step.start":
		reply.Result, reply.Error = stepStart(ctx, params, sessions.StartStep, started, id)
	case "session.start":
		reply.Result, reply.Error = sessionStart(ctx, params, sessions.Start, started, id)
	default:
		reply.Error = &Error{CodeMethodNotFound, "Method not found"}
	}
	if reply.Result != nil && sessions.Committed != nil && (method == "session.start" || publish) {
		var session StartResult
		if json.Unmarshal(reply.Result, &session) == nil {
			sessions.Committed(session.SessionID)
		}
	}
	if invocation.Finish != nil && (reply.Result == nil || !isWrite) {
		size := len(reply.Result)
		rejection := reply.Error
		if rejection == nil && reply.Result == nil {
			rejection = &Error{CodeInternalError, "RPC response exceeds 8 MiB"}
			size = -1
		} else if rejection != nil {
			size = errorSize(rejection)
			const envelope = `{"jsonrpc":"2.0","id":,"error":}` + "\n"
			if len(envelope)+len(id)+size > maxBodyBytes {
				reply.Error = nil
				rejection = &Error{CodeInternalError, "RPC response exceeds 8 MiB"}
				size = -1
			}
		} else if !reply.fits() {
			rejection = &Error{CodeInternalError, "RPC response exceeds 8 MiB"}
			reply.Result = nil
			size = -1
		}
		if err := invocation.Finish(context.WithoutCancel(ctx), rejection, size); err != nil {
			reply.Result = nil
			reply.Error = &Error{CodeInternalError, "Could not record query"}
			if err == ErrSessionNotFound {
				reply.Error = &Error{CodeSessionNotFound, "Session not found"}
			}
		}
	}
	if reply.Result == nil && reply.Error == nil {
		return reply, false, http.StatusRequestEntityTooLarge
	}
	return reply, false, http.StatusOK
}
