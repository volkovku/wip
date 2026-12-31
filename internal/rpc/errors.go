package rpc

// Standard JSON-RPC 2.0 errors.
const (
	CodeParseError     = -32700
	CodeInvalidRequest = -32600
	CodeMethodNotFound = -32601
	CodeInvalidParams  = -32602
	CodeInternalError  = -32603
)

// Application errors for session and step operations.
const (
	CodeSessionNotFound      = -32001
	CodeTaskNotFound         = -32002
	CodeStepNotFound         = -32003
	CodeStepFinished         = -32004
	CodeScopeClosed          = -32005
	CodeInvalidPlan          = -32006
	CodePlanNotFound         = -32007
	CodeRevisionNotFound     = -32008
	CodeDuplicatePlanID      = -32009
	CodeActiveTask           = -32010
	CodeRetiredTask          = -32011
	CodeLegacyPlan           = -32012
	CodePlanTooLarge         = -32013
	CodeLegacyTaskConflict   = -32014
	CodeStaleRevision        = -32015
	CodeApprovalRequired     = -32016
	CodeTaskClaimed          = -32017
	CodeStaleTask            = -32018
	CodeTaskBlocked          = -32019
	CodeAlreadyBlocked       = -32020
	CodeNotBlocked           = -32021
	CodeTaskTooLarge         = -32022
	CodeTaskEvidencePending  = -32023
	CodeSessionPaused        = -32024
	CodeSessionNotPaused     = -32025
	CodeSessionPending       = -32026
	CodeInvalidPosition      = -32030
	CodeInvalidDependency    = -32031
	CodeDuplicateDependency  = -32032
	CodeDependencyCycle      = -32033
	CodeLinkedTask           = -32034
	CodeDependencyNotFound   = -32035
	CodeRequirementNotFound  = -32036
	CodeCriterionNotFound    = -32037
	CodeDuplicateCheck       = -32038
	CodeCheckNotFound        = -32039
	CodeCheckpointNotFound   = -32040
	CodeStaleCheckpoint      = -32041
	CodeSourceConflict       = -32042
	CodeStaleSource          = -32043
	CodeExampleNotFound      = -32044
	CodeTaskOpen             = -32050
	CodeUnmappedCriteria     = -32051
	CodeUnmappedItemNotFound = -32052
	CodeQuestions            = -32053
	CodeStaleReview          = -32060
	CodeInvalidCorrection    = -32061
	CodeBatchConflict        = -32062
	CodeUsageConflict        = -32070
	CodeUsageLimit           = -32071
	CodeUsageNotFound        = -32072
)
