package execution

// Protocol identifies a load-test transport.
// Add new constants here to register a new protocol; no other domain code changes needed.
const (
	ProtocolHTTP = "http"
	ProtocolGRPC = "grpc"
)
