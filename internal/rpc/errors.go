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
	CodeSessionNotFound = -32001
	CodeTaskNotFound    = -32002
	CodeStepNotFound    = -32003
	CodeStepFinished    = -32004
	CodeScopeClosed     = -32005
)
