package analytics

type Repository interface {
	ListRuns() ([]Run, error)
	GetRun(runID string) (*Run, error)
	GetRunRequestStats(runID string) ([]RequestStat, error)
	CreateRun(run *Run) error
	UpdateRun(run *Run) error
	CreateRequestStats(stats []RequestStat) error
	CountRuns() (int64, error)
}

type TimeSeriesRepository interface {
	GetRunHistory(runID string) ([]HistoryData, error)
	HasHistory(runID string) (bool, error)
	CreateHistory(runID string, history []HistoryData) error
	GetRunsByScheduledRunID(scheduledRunID string) ([]string, error)
}
