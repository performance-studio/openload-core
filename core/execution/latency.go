package execution

// PreferredLatencyTimes returns the most-specific latency series available.
//
// For WebSocket routes: message times > handshake times > raw response times.
// For HTTP routes all three are the same slice, so the fallback is returned.
//
// This encodes how each protocol measures latency, which is why it lives here
// rather than next to the snapshot builder that consumes it.
func PreferredLatencyTimes(messageTimes, handshakeTimes, fallbackTimes []float64) []float64 {
	if len(messageTimes) > 0 {
		return messageTimes
	}
	if len(handshakeTimes) > 0 {
		return handshakeTimes
	}
	return fallbackTimes
}
