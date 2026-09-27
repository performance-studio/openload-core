package execution

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPreferredLatencyTimes_MessageFirst(t *testing.T) {
	t.Parallel()
	msg := []float64{1, 2, 3}
	hs := []float64{4, 5, 6}
	resp := []float64{7, 8, 9}
	got := PreferredLatencyTimes(msg, hs, resp)
	assert.True(t, len(got) > 0 && &got[0] == &msg[0], "expected message slice to be returned when non-empty")
}

func TestPreferredLatencyTimes_HandshakeFallback(t *testing.T) {
	t.Parallel()
	hs := []float64{4, 5, 6}
	resp := []float64{7, 8, 9}
	got := PreferredLatencyTimes(nil, hs, resp)
	assert.True(t, len(got) > 0 && &got[0] == &hs[0], "expected handshake slice when message is empty")
}

func TestPreferredLatencyTimes_ResponseFallback(t *testing.T) {
	t.Parallel()
	resp := []float64{7, 8, 9}
	got := PreferredLatencyTimes(nil, nil, resp)
	assert.True(t, len(got) > 0 && &got[0] == &resp[0], "expected response slice when message and handshake are empty")
}

func TestPreferredLatencyTimes_AllEmpty(t *testing.T) {
	t.Parallel()
	assert.Nil(t, PreferredLatencyTimes(nil, nil, nil))
}

func TestPreferredLatencyTimes_EmptyMessageSkipped(t *testing.T) {
	t.Parallel()
	msg := []float64{}
	hs := []float64{10}
	got := PreferredLatencyTimes(msg, hs, nil)
	assert.Equal(t, []float64{10}, got, "empty message should fall through to handshake")
}

func TestPreferredLatencyTimes_EmptyHandshakeSkipped(t *testing.T) {
	t.Parallel()
	resp := []float64{42}
	got := PreferredLatencyTimes(nil, []float64{}, resp)
	assert.Equal(t, []float64{42}, got, "empty handshake should fall through to response")
}
