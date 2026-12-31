// Package bootstrap starts and discovers the local service.
package bootstrap

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/dashboard"
	"github.com/volkovku/wip/internal/server/store"
	"golang.org/x/sys/unix"
)

func State(ctx context.Context) rpc.State {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	owner, err := probe(ctx, 0)
	if err == nil && owner.fingerprint == "" {
		return rpc.State{State: "stopped"}
	}
	if err == nil {
		if current, err := verify(ctx, owner.fingerprint); err == nil {
			return rpc.State{State: "running", Endpoint: &current.Endpoint}
		}
	}
	return rpc.State{State: "unavailable"}
}

func verify(ctx context.Context, id string) (record, error) {
	current, err := discover(id)
	if err != nil {
		return record{}, err
	}
	if _, err := rpc.Query(ctx, current.Endpoint, current.Credential); err != nil {
		return record{}, err
	}
	return current, nil
}

func Start(ctx context.Context) (rpc.State, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	switch state := State(ctx); state.State {
	case "running":
		return state, nil
	case "unavailable":
		return waitForOwner(ctx)
	}
	executable, err := os.Executable()
	if err != nil {
		return rpc.State{}, err
	}
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return rpc.State{}, err
	}
	parent := os.NewFile(uintptr(pair[0]), "parent")
	child := os.NewFile(uintptr(pair[1]), "child")
	defer child.Close()
	conn, err := net.FileConn(parent)
	parent.Close()
	if err != nil {
		return rpc.State{}, err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	cmd := exec.Command(executable, "__serve")
	cmd.ExtraFiles = []*os.File{child}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return rpc.State{}, err
	}
	child.Close()
	// Until readiness is confirmed, only this invocation may terminate its child.
	confirmed := false
	defer func() {
		if !confirmed {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	reader := bufio.NewReader(io.LimitReader(conn, 4096))
	message, err := reader.ReadString('\n')
	if err != nil {
		return rpc.State{}, errors.New("server startup failed before readiness")
	}
	if strings.HasPrefix(message, "dashboard-password: ") {
		return rpc.State{}, errors.New(strings.TrimSpace(message))
	}
	switch message {
	case "busy\n":
		cmd.Wait()
		confirmed = true
		return waitForOwner(ctx)
	case "failed\n":
		return rpc.State{}, errors.New("server store initialization failed")
	}
	var current record
	if err := json.Unmarshal([]byte(message), &current); err != nil {
		return rpc.State{}, errors.New("invalid startup reply")
	}
	state, err := rpc.Query(ctx, current.Endpoint, current.Credential)
	if err != nil {
		return rpc.State{}, fmt.Errorf("verify server readiness: %w", err)
	}
	if _, err := io.WriteString(conn, "ready\n"); err != nil {
		return rpc.State{}, err
	}
	ack, err := reader.ReadString('\n')
	if ack == "runtime\n" {
		return rpc.State{}, errors.New("could not publish private runtime record")
	}
	if err != nil || ack != "started\n" {
		return rpc.State{}, errors.New("server did not confirm startup")
	}
	confirmed = true
	cmd.Process.Release()
	return state, nil
}

func waitForOwner(ctx context.Context) (rpc.State, error) {
	for {
		if state := State(ctx); state.State == "running" {
			return state, nil
		}
		select {
		case <-ctx.Done():
			return rpc.State{}, errors.New("could not verify the existing server")
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// Serve runs only in the detached child. Descriptor 3 is the startup channel.
func Serve() error {
	file := os.NewFile(3, "startup")
	conn, err := net.FileConn(file)
	file.Close()
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	owner, err := acquire()
	if errors.Is(err, unix.EADDRINUSE) {
		_, err = io.WriteString(conn, "busy\n")
		return err
	}
	if err != nil {
		return err
	}
	defer owner.Close()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := store.Open(ctx)
	if err != nil {
		io.WriteString(conn, "failed\n")
		return err
	}
	var id string
	defer func() {
		db.Close()
		if id != "" {
			removeRecord(id)
		}
	}()
	current := record{Endpoint: "http://" + listener.Addr().String() + "/rpc", Credential: rand.Text()}
	stopping := make(chan struct{})
	view, err := dashboard.New(listener.Addr().String(), db, stopping)
	if err != nil {
		fmt.Fprintf(conn, "dashboard-password: %v\n", err)
		return err
	}
	rpcHandler := rpc.Handler(current.Endpoint, current.Credential, func() { close(stopping) }, rpc.SessionMethods{
		SetCheckpoint:    store.SetCheckpoint(db, time.Now),
		PatchCheckpoint:  store.PatchCheckpoint(db, time.Now),
		ShowCheckpoint:   store.ShowCheckpoint(db),
		ReopenTask:       store.ReopenTask(db, time.Now),
		Committed:        view.Notify,
		EditPlan:         store.EditPlan(db, time.Now),
		ListPlan:         store.ListPlan(db),
		Projects:         store.ProjectList(db),
		Sessions:         store.SessionList(db),
		FinishSession:    store.FinishSession(db, time.Now),
		RecordReview:     store.RecordReview(db, time.Now),
		AddCorrections:   store.AddCorrections(db, time.Now),
		CheckCorrection:  store.CheckCorrection(db, time.Now),
		RecordTaskReview: store.RecordTaskReview(db, time.Now),
		PauseSession:     store.PauseSession(db, time.Now),
		ResumeSession:    store.ResumeSession(db, time.Now),
		Start:            store.StartSession(db),
		Export:           store.ExportSession(db),
		Status:           store.SessionStatus(db),
		Stats:            store.SessionStats(db, time.Now),
		Next:             store.SessionNext(db),
		Context:          store.SessionContext(db),
		ContextView:      store.SessionContextView(db),
		TaskShow:         store.TaskShow(db),
		History:          store.History(db),
		TaskList:         store.TaskList(db),
		TrackQuery:       store.TrackQuery(db, time.Now),
		ReportRejection:  store.ReportRejection(db),
		AddComment:       store.AddComment(db, time.Now),
		AddDecision:      store.AddDecision(db, time.Now),
		StartTask:        store.StartTask(db, time.Now),
		BlockTask:        store.BlockTask(db, time.Now),
		CompleteTask:     store.CompleteTask(db, time.Now),
		HandoffTask:      store.HandoffTask(db, time.Now),
		RecordCheck:      store.RecordCheck(db, time.Now),
		RecordCheckBatch: store.RecordCheckBatch(db, time.Now),
		AddUsage:         store.AddUsage(db, time.Now),
		UsageSummary:     store.UsageSummary(db),
		ListUsage:        store.ListUsage(db),
		UnblockTask:      store.UnblockTask(db, time.Now),
		RejectPlan:       store.RejectPlan(db, time.Now),
		ApprovePlan:      store.ApprovePlan(db, time.Now),
		WaitPlan:         store.WaitPlan(db, view.Subscribe, stopping),
		DraftPlan:        store.DraftPlan(db, time.Now),
		DiscardPlan:      store.DiscardPlan(db, time.Now),
		ImportPlan:       store.ImportPlan(db, time.Now),
		ValidatePlan:     store.ValidatePlan(db),
		ReadPlan:         store.ReadPlan(db),
		PlanScope:        store.PlanScope(db),
		StartStep:        store.StartStep(db, time.Now),
		FinishStep:       store.FinishStep(db, time.Now),
	})
	server := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/rpc" {
				rpcHandler.ServeHTTP(w, r)
				return
			}
			view.ServeHTTP(w, r)
		}),
		ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second,
	}
	defer server.Close()
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	// Only the launching parent receives the credential until it verifies the HTTP reply.
	if err := json.NewEncoder(conn).Encode(current); err != nil {
		return err
	}
	ack, err := bufio.NewReader(io.LimitReader(conn, 6)).ReadString('\n')
	if err != nil || ack != "ready\n" {
		return errors.New("startup was not confirmed")
	}
	id, err = publish(current)
	if err != nil {
		io.WriteString(conn, "runtime\n")
		return err
	}
	if _, err := io.WriteString(conn, "started\n"); err != nil {
		return err
	}
	conn.Close()
	go announce(owner, id)
	select {
	case err := <-done:
		return err
	case <-stopping:
		shutdown, cancel := context.WithTimeout(context.Background(), 7*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func Stop(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	owner, err := probe(ctx, 0)
	if err != nil {
		return err
	}
	if owner.fingerprint == "" {
		return errors.New("server is stopped. Run wip server-start")
	}
	current, err := discover(owner.fingerprint)
	if err != nil {
		return err
	}
	fd, err := unix.PidfdOpen(owner.pid, 0)
	if err == nil {
		defer unix.Close(fd)
	} else if !errors.Is(err, unix.ENOSYS) && !errors.Is(err, unix.EPERM) && !errors.Is(err, unix.EACCES) {
		return fmt.Errorf("track server shutdown: %w", err)
	}
	if err := rpc.Stop(ctx, current.Endpoint, current.Credential); err != nil {
		return err
	}
	if err == nil {
		return waitForExit(ctx, fd)
	}
	return waitForRelease(ctx, owner)
}
