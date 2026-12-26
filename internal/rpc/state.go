package rpc

import (
	"context"
	"encoding/json"
)

type State struct {
	State    string  `json:"state"`
	Endpoint *string `json:"endpoint"`
}

func Query(ctx context.Context, endpoint, credential string) (State, error) {
	state, err := callState(ctx, endpoint, credential, "server.state")
	if err == nil && (state.State != "running" || state.Endpoint == nil || *state.Endpoint != endpoint) {
		return State{}, ErrProtocol
	}
	return state, err
}

func Stop(ctx context.Context, endpoint, credential string) error {
	state, err := callState(ctx, endpoint, credential, "server.stop")
	if err == nil && (state.State != "stopped" || state.Endpoint != nil) {
		return ErrProtocol
	}
	return err
}

func callState(ctx context.Context, endpoint, credential, method string) (State, error) {
	raw, err := call(ctx, endpoint, credential, method, struct{}{})
	if err != nil {
		return State{}, err
	}
	result := object(raw)
	var state State
	if len(result) != 2 || result["state"] == nil || result["endpoint"] == nil || json.Unmarshal(raw, &state) != nil {
		return State{}, ErrProtocol
	}
	return state, nil
}
