package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"openload-backend/core/fleet"
)

type Config struct {
	Host          string
	Port          string
	Address       string
	DatabaseURL   string
	ClickHouseURL string

	// Object storage – optional. All fields must be set to enable S3 archival.
	// S3Endpoint is empty for AWS; set it for MinIO / Cloudflare R2 / etc.
	S3Endpoint  string
	S3Bucket    string
	S3Region    string
	S3AccessKey string
	S3SecretKey string

	// RetentionDays is the number of days after a run ends before it is
	// automatically archived to S3. 0 means retention is disabled.
	RetentionDays int

	// MaxRetentionDays is the upper bound on how long archived data is kept in S3.
	// Runs whose archived_at is older than this are permanently deleted (S3 + postgres).
	// 0 means keep forever (disabled). Independent of RetentionDays.
	MaxRetentionDays int

	// PprofAddr is the listen address of the runtime profiling server, e.g.
	// ":6060". Empty (the default) disables profiling: the endpoints expose
	// process internals and can dump the whole heap, so they are opt-in.
	PprofAddr string

	APIToken      string
	FleetToken    string
	CORSOrigins   []string
	EnableSwagger bool
	EnableMonitor bool

	MCPAddr           string
	MCPToken          string
	MCPReadOnly       bool
	MCPSessionTimeout time.Duration

	// --- distributed load generation (see docs/distributed-load-generation.md) ---

	// Role is "master" or "worker". Default "master", so an existing
	// single-pod deployment keeps working with no configuration change: it
	// becomes a fleet of one that never dispatches a shard.
	Role string

	// InternalAddr is the listen address of the fleet API (worker registration,
	// heartbeats, digests, results). Kept off the public port so the
	// coordination plane is not reachable from wherever the UI is.
	InternalAddr string

	// MasterURL is the master's internal base URL, used by workers only.
	MasterURL string

	// MasterLoadShare caps the fraction of a run's load the master takes for
	// itself, in [0, 1]. The master is also the API server and the only DB
	// writer, so it must keep headroom: at 1.0 a heavy run would starve the UI
	// that reports on it.
	MasterLoadShare float64

	// MasterPressureCeiling is the CPU/RAM pressure at which the master stops
	// accepting load onto itself, in [0, 1].
	MasterPressureCeiling float64

	// MasterTimeout is how long a worker keeps generating without hearing from
	// the master before aborting its shard. Long enough to ride out a rolling
	// restart or a blip; short enough that an orphaned worker does not keep
	// hammering a target nobody is measuring.
	MasterTimeout time.Duration

	// WorkerHeartbeat is the worker poll interval for liveness and progress
	// digests. Assignments are pushed directly by the master; heartbeats only
	// carry queued cancellations back.
	WorkerHeartbeat time.Duration
}

// IsWorker reports whether this process boots as a fleet worker.
func (c Config) IsWorker() bool { return c.Role == fleet.RoleWorker }

// FleetEnabled reports whether the master should coordinate workers. Workers
// only ever register with a master, so a master with none simply runs
// everything itself, exactly as before the fleet existed.
func (c Config) MCPEnabled() bool { return c.MCPAddr != "" }

func (c Config) FleetEnabled() bool { return c.InternalAddr != "" }

// PprofEnabled reports whether the runtime profiling server should be started.
func (c Config) PprofEnabled() bool { return c.PprofAddr != "" }

// S3Enabled reports whether all required S3 fields are present.
func (c Config) S3Enabled() bool {
	return c.S3Bucket != "" && c.S3Region != "" &&
		c.S3AccessKey != "" && c.S3SecretKey != ""
}

// RetentionEnabled reports whether automatic run archival is active.
// Both S3 credentials and a positive RetentionDays are required.
func (c Config) RetentionEnabled() bool {
	return c.S3Enabled() && c.RetentionDays > 0
}

// MaxRetentionEnabled reports whether the S3 purge pass is active.
// Requires S3 credentials and a positive MaxRetentionDays.
func (c Config) MaxRetentionEnabled() bool {
	return c.S3Enabled() && c.MaxRetentionDays > 0
}

func Load() Config {
	host := getEnv("HOST", "0.0.0.0")
	port := getEnv("PORT", "8182")
	databaseURL := getEnv(
		"DATABASE_URL",
		"postgres://openload:openload@localhost:5432/openload?sslmode=disable",
	)
	clickhouseURL := getEnv(
		"CLICKHOUSE_URL",
		"tcp://clickhouse:9000/openload?username=openload&password=openload",
	)

	retentionDays, _ := strconv.Atoi(getEnv("RETENTION_DAYS", "0"))
	maxRetentionDays, _ := strconv.Atoi(getEnv("S3_MAX_RETENTION_DAYS", "0"))

	role := strings.ToLower(getEnv("OPENLOAD_ROLE", fleet.RoleMaster))
	if role != fleet.RoleWorker {
		role = fleet.RoleMaster
	}

	// A worker with no internal listener could never be reached, so it defaults
	// the address on. A master defaults it off: coordination is opt-in, and a
	// lone master must keep behaving exactly as it did before the fleet.
	internalDefault := ""
	if role == fleet.RoleWorker {
		internalDefault = ":9090"
	}

	masterLoadShare := getFloat("MASTER_LOAD_SHARE", 0.5, 0, 1)
	pressureCeiling := getFloat("MASTER_PRESSURE_CEILING", 0.95, 0, 1)
	masterTimeout := getPositiveDuration("MASTER_TIMEOUT_SECONDS", 30*time.Second)
	workerHeartbeat := getPositiveDuration("WORKER_HEARTBEAT_SECONDS", 2*time.Second)

	// A heartbeat at or above the timeout means a worker is declared lost
	// between two consecutive beats — every run would abort itself. Clamp
	// rather than reject: a fleet that refuses to boot over a tuning typo is
	// worse than one that quietly keeps a sane cadence.
	if workerHeartbeat >= masterTimeout {
		workerHeartbeat = masterTimeout / 4
		if workerHeartbeat < time.Second {
			workerHeartbeat = time.Second
		}
	}

	return Config{
		Host:          host,
		Port:          port,
		Address:       fmt.Sprintf("%s:%s", host, port),
		DatabaseURL:   databaseURL,
		ClickHouseURL: clickhouseURL,

		S3Endpoint:  getEnv("S3_ENDPOINT", ""),
		S3Bucket:    getEnv("S3_BUCKET", ""),
		S3Region:    getEnv("S3_REGION", ""),
		S3AccessKey: getEnv("AWS_ACCESS_KEY_ID", ""),
		S3SecretKey: getEnv("AWS_SECRET_ACCESS_KEY", ""),

		RetentionDays:    retentionDays,
		MaxRetentionDays: maxRetentionDays,

		PprofAddr:     getEnv("PPROF_ADDR", ""),
		APIToken:      getEnv("OPENLOAD_API_TOKEN", ""),
		FleetToken:    getEnv("OPENLOAD_FLEET_TOKEN", ""),
		CORSOrigins:   getCSV("OPENLOAD_CORS_ORIGINS", "http://localhost:8180"),
		EnableSwagger: getEnv("ENABLE_SWAGGER", "false") == "true",
		EnableMonitor: getEnv("ENABLE_MONITOR", "false") == "true",
		MCPAddr:       getEnv("OPENLOAD_MCP_ADDR", ""),
		MCPToken:      getEnv("OPENLOAD_MCP_TOKEN", ""),
		MCPReadOnly:   getEnv("OPENLOAD_MCP_READ_ONLY", "true") != "false",
		MCPSessionTimeout: getPositiveDuration(
			"OPENLOAD_MCP_SESSION_TIMEOUT_SECONDS", 15*time.Minute,
		),

		Role:                  role,
		InternalAddr:          getEnv("OPENLOAD_INTERNAL_ADDR", internalDefault),
		MasterURL:             strings.TrimSuffix(getEnv("MASTER_URL", ""), "/"),
		MasterLoadShare:       masterLoadShare,
		MasterPressureCeiling: pressureCeiling,
		MasterTimeout:         masterTimeout,
		WorkerHeartbeat:       workerHeartbeat,
	}
}

func (c Config) Validate() error {
	if c.MCPEnabled() && c.MCPToken == "" {
		return fmt.Errorf("OPENLOAD_MCP_TOKEN is required when MCP is enabled")
	}
	if c.FleetEnabled() && c.FleetToken == "" {
		return fmt.Errorf("OPENLOAD_FLEET_TOKEN is required when fleet coordination is enabled")
	}
	if c.IsWorker() && c.MasterURL == "" {
		return fmt.Errorf("MASTER_URL is required for workers")
	}
	for name, address := range map[string]string{
		"server":   c.Address,
		"internal": c.InternalAddr,
		"pprof":    c.PprofAddr,
		"mcp":      c.MCPAddr,
	} {
		if address == "" {
			continue
		}
		if _, _, err := net.SplitHostPort(address); err != nil {
			return fmt.Errorf("invalid %s listen address %q: %w", name, address, err)
		}
	}
	for name, rawURL := range map[string]string{
		"DATABASE_URL":   c.DatabaseURL,
		"CLICKHOUSE_URL": c.ClickHouseURL,
		"MASTER_URL":     c.MasterURL,
		"S3_ENDPOINT":    c.S3Endpoint,
	} {
		if rawURL == "" {
			continue
		}
		parsed, err := url.Parse(rawURL)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return fmt.Errorf("%s must be an absolute URL", name)
		}
	}
	s3FieldSet := c.S3Endpoint != "" || c.S3Bucket != "" || c.S3Region != "" ||
		c.S3AccessKey != "" || c.S3SecretKey != ""
	if s3FieldSet && !c.S3Enabled() {
		return fmt.Errorf("S3_BUCKET, S3_REGION, AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY must be set together")
	}
	if (c.RetentionDays > 0 || c.MaxRetentionDays > 0) && !c.S3Enabled() {
		return fmt.Errorf("retention requires complete S3 configuration")
	}
	if len(c.CORSOrigins) == 0 {
		return fmt.Errorf("OPENLOAD_CORS_ORIGINS must contain at least one origin")
	}
	return nil
}

func getCSV(key, fallback string) []string {
	var values []string
	for _, value := range strings.Split(getEnv(key, fallback), ",") {
		if value = strings.TrimSpace(value); value != "" {
			values = append(values, value)
		}
	}
	return values
}

// getFloat reads a float env var, clamping it into [lo, hi]. An unparseable or
// out-of-range value falls back to the default instead of failing the boot —
// these knobs tune behaviour, they do not gate correctness.
func getFloat(key string, fallback, lo, hi float64) float64 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return fallback
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// getPositiveDuration reads a whole-second env var. Zero and negatives fall
// back: a zero timeout would abort every shard instantly.
func getPositiveDuration(key string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	secs, err := strconv.Atoi(raw)
	if err != nil || secs <= 0 {
		return fallback
	}
	return time.Duration(secs) * time.Second
}

func getEnv(key string, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	return value
}
