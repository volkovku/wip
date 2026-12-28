package dashboard

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"github.com/volkovku/wip/internal/server/store"
)

var errTranslationBusy = errors.New("translation busy")

type translationJob struct {
	readers int
	cancel  context.CancelFunc
	done    chan struct{}
	parts   []string
	err     error
	saveMu  sync.Mutex
	saved   bool
}

// Join before the cache lookup so a concurrent miss cannot slip between a
// successful write and removal of the shared operation.
func (d *Dashboard) sharedTranslation(ctx context.Context, key store.TranslationKey, words []string) ([]string, error) {
	d.translationMu.Lock()
	job := d.pending[key]
	if job == nil {
		work, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		job = &translationJob{cancel: cancel, done: make(chan struct{})}
		d.pending[key] = job
		go d.runTranslation(work, job, key, words)
	}
	job.readers++
	d.translationMu.Unlock()
	defer func() {
		d.translationMu.Lock()
		job.readers--
		last := job.readers == 0
		if last {
			delete(d.pending, key)
			job.cancel()
		}
		d.translationMu.Unlock()
		if last {
			<-job.done
		}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-job.done:
	}
	if job.err != nil {
		return nil, job.err
	}
	// Persist with a live reader's context. If one tab closes during the write,
	// another reader can still save the completed result.
	job.saveMu.Lock()
	defer job.saveMu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !job.saved {
		if err := store.SaveTranslation(ctx, d.db, key, job.parts); err != nil {
			return nil, err
		}
		job.saved = true
	}
	return job.parts, nil
}

func (d *Dashboard) runTranslation(ctx context.Context, job *translationJob, key store.TranslationKey, words []string) {
	defer close(job.done)
	job.parts, job.err = store.ReadTranslation(ctx, d.db, key)
	if job.err != nil && !errors.Is(job.err, sql.ErrNoRows) {
		return
	}
	if job.err == nil && completeTranslation(job.parts, len(words)) {
		job.saved = true
		return
	}
	select {
	case d.translating <- struct{}{}:
		defer func() { <-d.translating }()
	default:
		job.err = errTranslationBusy
		return
	}
	job.parts, job.err = d.fetchTranslation(ctx, key.To, words)
	if job.err == nil && !completeTranslation(job.parts, len(words)) {
		job.err = errors.New("incomplete translation")
	}
}
