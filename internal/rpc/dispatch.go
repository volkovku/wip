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
	if isPlanEdit(method) {
		invocation, reply.Error = beginQuery(ctx, sessions.TrackQuery, method, params, started)
		if reply.Error != nil {
			return reply, false, http.StatusOK
		}
	}
	switch method {
	case "criterion.list", "requirement.list", "dependency.list", "session.history", "session.status", "session.next", "task.list", "task.show", "task.start", "task.block", "task.done", "task.unblock", "task.handoff", "task.check", "session.verify":
		invocation, reply.Error = beginQuery(ctx, sessions.TrackQuery, method, params, started)
		if reply.Error != nil {
			return reply, false, http.StatusOK
		}
	}
	if !valid {
		params = nil
	}
	switch method {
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
	case "task.edit":
		reply.Result, reply.Error = taskEdit(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "task.move":
		reply.Result, reply.Error = taskMove(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "task.delete":
		reply.Result, reply.Error = taskDelete(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "dependency.add":
		reply.Result, reply.Error = dependencyAdd(ctx, params, sessions.EditPlan, started, id, invocation.ID)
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
	case "criterion.add":
		reply.Result, reply.Error = criterionAdd(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "criterion.edit":
		reply.Result, reply.Error = criterionEdit(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "criterion.delete":
		reply.Result, reply.Error = criterionDelete(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "criterion.list":
		reply.Result, reply.Error = criterionList(ctx, params, sessions.ListPlan)
	case "task.add":
		reply.Result, reply.Error = taskAdd(ctx, params, sessions.EditPlan, started, id, invocation.ID)
	case "task.list":
		reply.Result, reply.Error = taskList(ctx, params, sessions)
	case "task.show":
		reply.Result, reply.Error = taskShow(ctx, params, sessions)
	case "session.history":
		reply.Result, reply.Error = sessionHistory(ctx, params, sessions, invocation.ID)
	case "session.next":
		reply.Result, reply.Error = sessionNext(ctx, params, sessions)
	case "session.verify":
		reply.Result, reply.Error = sessionVerify(ctx, params, sessions.RecordCheck, started, id, invocation.ID)
	case "session.status":
		reply.status = true
		reply.Result, reply.Error = sessionStatus(ctx, params, sessions)
	case "step.finish":
		reply.Result, reply.Error = stepFinish(ctx, params, sessions.FinishStep, started, id)
	case "plan.reject":
		reply.Result, reply.Error = planReject(ctx, params, sessions.RejectPlan, started, id)
	case "plan.approve":
		reply.Result, reply.Error = planApprove(ctx, params, sessions.ApprovePlan, started, id)
	case "plan.export":
		reply.Result, reply.Error = planExport(ctx, params, sessions.ReadPlan)
	case "plan.preview":
		reply.Result, reply.Error = planPreview(ctx, params, sessions.ReadPlan)
	case "plan.import":
		reply.Result, reply.Error = planImport(ctx, params, sessions.ImportPlan, started, id)
	case "task.check":
		reply.Result, reply.Error = taskCheck(ctx, params, sessions.RecordCheck, started, id, invocation.ID)
	case "task.handoff":
		reply.Result, reply.Error = taskHandoff(ctx, params, sessions.HandoffTask, started, id, invocation.ID)
	case "task.done":
		reply.Result, reply.Error = taskDone(ctx, params, sessions.CompleteTask, started, id, invocation.ID)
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
	if reply.Result != nil && sessions.Committed != nil {
		switch method {
		case "criterion.add", "criterion.edit", "criterion.delete", "requirement.add", "requirement.edit", "requirement.delete", "dependency.remove", "dependency.add", "task.delete", "task.edit", "task.move", "task.add", "session.start", "step.start", "step.finish", "task.start", "task.block", "task.done", "task.unblock", "task.handoff", "task.check", "session.verify", "plan.import", "plan.approve", "plan.reject":
			// The committed result contains the canonical ID, including on creation.
			var session StartResult
			if json.Unmarshal(reply.Result, &session) == nil {
				sessions.Committed(session.SessionID)
			}
		}
	}
	if invocation.Finish != nil && (reply.Result == nil || !isPlanEdit(method) && method != "task.start" && method != "task.done" && method != "task.block" && method != "task.unblock" && method != "task.handoff" && method != "task.check" && method != "session.verify") {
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
		}
	}
	if reply.Result == nil && reply.Error == nil {
		return reply, false, http.StatusRequestEntityTooLarge
	}
	return reply, false, http.StatusOK
}
