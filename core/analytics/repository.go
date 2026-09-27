package analytics

import "time"

// RunFilter holds parameters for paginated, filtered run queries.
type RunFilter struct {
	Search     string
	Status     string
	ProjectIID string
	ServiceIID string
	RunType    string // "all" | "usual" | "sched"
	Kind       string // "http" | "websocket" | "grpc" | "" (all)
	SortBy     string // "name" | "status" | "created_at"
	SortOrder  string // "asc" | "desc"
	Page       int
	PageSize   int
}

// PaginatedRuns is the result of a paginated run query.
type PaginatedRuns struct {
	Runs     []Run
	Total    int64
	Page     int
	PageSize int
}

type Repository interface {
	ListRuns() ([]Run, error)
	ListRunsPaginated(filter RunFilter) (*PaginatedRuns, error)
	GetRun(runID string) (*Run, error)
	ListRunsByIDs(runIDs []string) ([]Run, error)
	ListRunIDsInRange(fromID, toID string) ([]string, error)
	GetRunRequestStats(runID string) ([]RequestStat, error)
	GetRequestStatsByPrimaryIDs(primaryIDs []uint) (map[uint][]RequestStat, error)
	CreateRun(run *Run) error
	UpdateRun(run *Run) error
	CreateRequestStats(stats []RequestStat) error
	CountRuns() (int64, error)
	CountRunsByStatus(status string) (int64, error)
	DeleteRun(runID string) error
	DeleteRunsByScheduledRunID(scheduledRunID string) ([]string, error)
	GetRunsByScheduledRunIDPaginated(scheduledRunID string, page, pageSize int) (runIDs []string, total int, err error)
	// ListRunIDsEligibleForArchival returns run_ids of terminal, non-archived runs
	// for the given project/service. Either IID may be empty to skip that filter.
	ListRunIDsEligibleForArchival(projectIID, serviceIID string) ([]string, error)
	// ListRunIDsForRetention returns run_ids of terminal, non-archived runs whose
	// ended_at is before cutoff — used by the retention scheduler.
	ListRunIDsForRetention(cutoff time.Time) ([]string, error)
	// ListRunIDsForPurge returns run_ids of archived runs whose archived_at is
	// before cutoff — used by the max-retention purge pass.
	ListRunIDsForPurge(cutoff time.Time) ([]string, error)
}

type TimeSeriesRepository interface {
	GetRunHistory(runID string) ([]HistoryData, error)
	HasHistory(runID string) (bool, error)
	HasHistoryBatch(runIDs []string) (map[string]bool, error)
	CreateHistory(runID string, history []HistoryData) error
	CreateErrorEvents(runID string, events []ErrorEvent) error
	GetRunErrorEvents(runID string) ([]ErrorEvent, error)
	GetRunErrorEventsPaginated(runID string, offset, limit int) ([]ErrorEvent, error)
	GetRunErrorEventsCount(runID string) (int, error)
	DeleteRunData(runID string) error
	DeleteRunDataBatch(runIDs []string) error
}
