package dashboard

import (
	"context"
	"errors"
	"os"
	"os/exec"
)

type translationDiagnosticKey struct{}

// WithTranslationDiagnostics installs an in-process observer for a failed
// translation. The observer receives only a fixed failure class.
func WithTranslationDiagnostics(ctx context.Context, report func(string)) context.Context {
	return context.WithValue(ctx, translationDiagnosticKey{}, report)
}

func reportTranslationFailure(ctx context.Context, err error) {
	report, _ := ctx.Value(translationDiagnosticKey{}).(func(string))
	if report == nil {
		return
	}
	var exit *exec.ExitError
	var path *os.PathError
	switch {
	case errors.Is(err, context.DeadlineExceeded) && errors.Is(ctx.Err(), context.DeadlineExceeded):
		report("request deadline")
	case errors.Is(err, context.DeadlineExceeded):
		report("worker deadline")
	case errors.Is(err, context.Canceled):
		report("canceled")
	case errors.Is(err, errTranslationBusy):
		report("busy")
	case errors.As(err, &exit):
		report("worker exit")
	case errors.As(err, &path):
		report("filesystem")
	default:
		report("translation failure")
	}
}
