package rpc

import "encoding/json"

func serverStop() json.RawMessage {
	result, _ := json.Marshal(State{State: "stopped"})
	return result
}
