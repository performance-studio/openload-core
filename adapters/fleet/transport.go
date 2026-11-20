package fleet

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	domfleet "openload-backend/core/fleet"
)

// Fleet API paths, served on the internal listener.
const (
	PathRegister    = "/internal/v1/register"
	PathHeartbeat   = "/internal/v1/heartbeat"
	PathStartShard  = "/internal/v1/shards/start"
	PathCancelShard = "/internal/v1/shards/cancel"
	PathDigest      = "/internal/v1/digest"
	PathResult      = "/internal/v1/result"
	PathFleetInfo   = "/internal/v1/fleet"
)

// newInternalClient builds the HTTP client used for master↔worker traffic.
//
// Deliberately not the SSRF-hardened client used for user-supplied targets:
// fleet peers are private cluster addresses, which that client exists to
// reject. The addresses here come from the operator's own deployment, never
// from a run configuration.
func newInternalClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DialContext:         (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
			MaxIdleConns:        64,
			MaxIdleConnsPerHost: 16,
			IdleConnTimeout:     90 * time.Second,
		},
	}
}

// HTTPDispatcher sends shard assignments from the master to workers.
type HTTPDispatcher struct {
	client *http.Client
	token  string
}

func NewHTTPDispatcher(timeout time.Duration, tokens ...string) *HTTPDispatcher {
	return &HTTPDispatcher{client: newInternalClient(timeout), token: optionalToken(tokens)}
}

func optionalToken(tokens []string) string {
	if len(tokens) == 0 {
		return ""
	}
	return tokens[0]
}

func (d *HTTPDispatcher) StartShard(ctx context.Context, worker domfleet.Worker, a domfleet.ShardAssignment) error {
	return postJSON(ctx, d.client, worker.Address+PathStartShard, a, nil, d.token)
}

func (d *HTTPDispatcher) CancelShard(ctx context.Context, worker domfleet.Worker, runID string) error {
	body := map[string]string{"run_id": runID}
	return postJSON(ctx, d.client, worker.Address+PathCancelShard, body, nil, d.token)
}

// MasterClient is the worker's side of the wire.
type MasterClient struct {
	baseURL string
	client  *http.Client
	token   string
}

func NewMasterClient(baseURL string, timeout time.Duration, tokens ...string) *MasterClient {
	return &MasterClient{
		baseURL: baseURL,
		client:  newInternalClient(timeout),
		token:   optionalToken(tokens),
	}
}

func (c *MasterClient) Register(ctx context.Context, req domfleet.RegisterRequest) (domfleet.RegisterResponse, error) {
	var out domfleet.RegisterResponse
	err := postJSON(ctx, c.client, c.baseURL+PathRegister, req, &out, c.token)
	return out, err
}

func (c *MasterClient) Heartbeat(ctx context.Context, req domfleet.HeartbeatRequest) (domfleet.HeartbeatResponse, error) {
	var out domfleet.HeartbeatResponse
	err := postJSON(ctx, c.client, c.baseURL+PathHeartbeat, req, &out, c.token)
	return out, err
}

func (c *MasterClient) SendDigest(ctx context.Context, d domfleet.Digest) error {
	return postJSON(ctx, c.client, c.baseURL+PathDigest, d, nil, c.token)
}

func (c *MasterClient) SendResult(ctx context.Context, r domfleet.ShardResult) error {
	return postJSON(ctx, c.client, c.baseURL+PathResult, r, nil, c.token)
}

// maxInternalResponseBytes bounds what a peer can make us buffer. Fleet
// responses are small control messages; anything larger is a bug or an
// impostor, and reading it unbounded would hand a peer an OOM lever.
const maxInternalResponseBytes = 1 << 20

func postJSON(ctx context.Context, client *http.Client, url string, body, out any, token string) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	limited := io.LimitReader(resp.Body, maxInternalResponseBytes)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%s: unexpected status %d: %s", url, resp.StatusCode, truncate(string(raw), 200))
	}

	if out == nil || len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
