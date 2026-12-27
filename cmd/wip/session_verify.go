package main

import (
	"context"
	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func sessionVerify(ctx context.Context, op cli.Operation) error {
	params, err := checkParams(op)
	if err != nil {
		return localInputError{err}
	}
	result, err := bootstrap.VerifySession(ctx, params)
	return writeCheck(op, result, err)
}
