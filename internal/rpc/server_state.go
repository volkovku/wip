package rpc

import "encoding/json"

func serverState(endpoint string) json.RawMessage {
	result, _ := json.Marshal(State{State: "running", Endpoint: &endpoint})
	return result
}
