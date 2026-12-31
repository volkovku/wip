package rpc_test

import (
	"encoding/json"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestRPCErrorCodes(t *testing.T) {
	for _, tc := range []struct {
		name       string
		code, wire int
	}{
		{"CodeParseError", rpc.CodeParseError, -32700},
		{"CodeInvalidRequest", rpc.CodeInvalidRequest, -32600},
		{"CodeMethodNotFound", rpc.CodeMethodNotFound, -32601},
		{"CodeInvalidParams", rpc.CodeInvalidParams, -32602},
		{"CodeInternalError", rpc.CodeInternalError, -32603},
		{"CodeSessionNotFound", rpc.CodeSessionNotFound, -32001},
		{"CodeTaskNotFound", rpc.CodeTaskNotFound, -32002},
		{"CodeStepNotFound", rpc.CodeStepNotFound, -32003},
		{"CodeStepFinished", rpc.CodeStepFinished, -32004},
		{"CodeScopeClosed", rpc.CodeScopeClosed, -32005},
		{"CodeInvalidPlan", rpc.CodeInvalidPlan, -32006},
		{"CodePlanNotFound", rpc.CodePlanNotFound, -32007},
		{"CodeRevisionNotFound", rpc.CodeRevisionNotFound, -32008},
		{"CodeDuplicatePlanID", rpc.CodeDuplicatePlanID, -32009},
		{"CodeActiveTask", rpc.CodeActiveTask, -32010},
		{"CodeRetiredTask", rpc.CodeRetiredTask, -32011},
		{"CodeLegacyPlan", rpc.CodeLegacyPlan, -32012},
		{"CodePlanTooLarge", rpc.CodePlanTooLarge, -32013},
		{"CodeLegacyTaskConflict", rpc.CodeLegacyTaskConflict, -32014},
		{"CodeStaleRevision", rpc.CodeStaleRevision, -32015},
		{"CodeApprovalRequired", rpc.CodeApprovalRequired, -32016},
		{"CodeTaskClaimed", rpc.CodeTaskClaimed, -32017},
		{"CodeStaleTask", rpc.CodeStaleTask, -32018},
		{"CodeTaskBlocked", rpc.CodeTaskBlocked, -32019},
		{"CodeAlreadyBlocked", rpc.CodeAlreadyBlocked, -32020},
		{"CodeNotBlocked", rpc.CodeNotBlocked, -32021},
		{"CodeTaskTooLarge", rpc.CodeTaskTooLarge, -32022},
		{"CodeTaskEvidencePending", rpc.CodeTaskEvidencePending, -32023},
		{"CodeSessionPaused", rpc.CodeSessionPaused, -32024},
		{"CodeSessionNotPaused", rpc.CodeSessionNotPaused, -32025},
		{"CodeSessionPending", rpc.CodeSessionPending, -32026},
		{"CodeInvalidPosition", rpc.CodeInvalidPosition, -32030},
		{"CodeInvalidDependency", rpc.CodeInvalidDependency, -32031},
		{"CodeDuplicateDependency", rpc.CodeDuplicateDependency, -32032},
		{"CodeDependencyCycle", rpc.CodeDependencyCycle, -32033},
		{"CodeLinkedTask", rpc.CodeLinkedTask, -32034},
		{"CodeDependencyNotFound", rpc.CodeDependencyNotFound, -32035},
		{"CodeRequirementNotFound", rpc.CodeRequirementNotFound, -32036},
		{"CodeCriterionNotFound", rpc.CodeCriterionNotFound, -32037},
		{"CodeDuplicateCheck", rpc.CodeDuplicateCheck, -32038},
		{"CodeCheckNotFound", rpc.CodeCheckNotFound, -32039},
		{"CodeCheckpointNotFound", rpc.CodeCheckpointNotFound, -32040},
		{"CodeStaleCheckpoint", rpc.CodeStaleCheckpoint, -32041},
		{"CodeSourceConflict", rpc.CodeSourceConflict, -32042},
		{"CodeStaleSource", rpc.CodeStaleSource, -32043},
		{"CodeExampleNotFound", rpc.CodeExampleNotFound, -32044},
		{"CodeTaskOpen", rpc.CodeTaskOpen, -32050},
		{"CodeUnmappedCriteria", rpc.CodeUnmappedCriteria, -32051},
		{"CodeQuestions", rpc.CodeQuestions, -32053},
		{"CodeUnmappedItemNotFound", rpc.CodeUnmappedItemNotFound, -32052},
		{"CodeStaleReview", rpc.CodeStaleReview, -32060},
		{"CodeInvalidCorrection", rpc.CodeInvalidCorrection, -32061},
		{"CodeBatchConflict", rpc.CodeBatchConflict, -32062},
		{"CodeUsageConflict", rpc.CodeUsageConflict, -32070},
		{"CodeUsageLimit", rpc.CodeUsageLimit, -32071},
		{"CodeUsageNotFound", rpc.CodeUsageNotFound, -32072},
	} {
		if tc.code != tc.wire {
			t.Errorf("%s = %d, want %d", tc.name, tc.code, tc.wire)
		}
	}
}

func hasErrorCode(body string, code int) bool {
	var reply struct{ Error *rpc.Error }
	return json.Unmarshal([]byte(body), &reply) == nil && reply.Error != nil && reply.Error.Code == code
}
