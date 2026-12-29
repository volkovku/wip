package main

import (
	"encoding/json"
	"errors"
	"os"

	"github.com/volkovku/wip/internal/rpc"
)

func planError(err error) error {
	var rejected *rpc.Error
	if errors.As(err, &rejected) {
		switch rejected.Code {
		case rpc.CodeApprovalRequired:
			return errors.New(rejected.Message)
		case rpc.CodeUnmappedItemNotFound, rpc.CodeExampleNotFound, rpc.CodeCheckNotFound, rpc.CodeDuplicateCheck, rpc.CodeCriterionNotFound, rpc.CodeRequirementNotFound, rpc.CodeDependencyNotFound, rpc.CodeInvalidDependency, rpc.CodeDuplicateDependency, rpc.CodeDependencyCycle, rpc.CodeLinkedTask:
			return errors.New(rejected.Message)
		case rpc.CodeTaskNotFound:
			return errors.New(rejected.Message)
		case rpc.CodeInvalidPosition:
			return rpc.ErrInvalidPosition
		case rpc.CodeStaleRevision:
			return rpc.ErrStaleRevision
		case rpc.CodePlanTooLarge:
			return rpc.ErrPlanTooLarge
		case rpc.CodePlanNotFound:
			return errors.New("no plan. Import a plan first")
		case rpc.CodeRevisionNotFound:
			return errors.New("revision not found. Check --revision")
		case rpc.CodeLegacyTaskConflict:
			return rpc.ErrLegacyTaskConflict
		case rpc.CodeLegacyPlan:
			return errors.New("legacy checklists are for first import only. Run plan-export and edit the explicit IDs")
		case rpc.CodeActiveTask:
			return errors.New("cannot remove an active task. Finish its open steps first")
		case rpc.CodeRetiredTask:
			return errors.New("retired task ID. Use a new ID")
		case rpc.CodeDuplicatePlanID:
			return errors.New("duplicate task, requirement or criterion ID. Check question IDs too")
		case rpc.CodeQuestions:
			return rpc.ErrQuestions
		case rpc.CodeUnmappedCriteria:
			return rpc.ErrUnmappedCriteria
		case rpc.CodeInvalidPlan:
			return errors.New("invalid plan Markdown. Check the goal, task IDs and sections")
		case rpc.CodeScopeClosed:
			return errors.New("session closed. Select an open session")
		}
	}
	return stepError(err)
}

func writePlan(jsonMode bool, result any, doc string) error {
	if jsonMode {
		return json.NewEncoder(os.Stdout).Encode(result)
	}
	_, err := os.Stdout.WriteString(doc)
	return err
}
