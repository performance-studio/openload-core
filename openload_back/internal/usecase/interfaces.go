package usecase

import "openload-backend/internal/entity"

type AnalyticsRepository interface {
	ListRuns() ([]entity.Run, error)
	GetRun(runID string) (*entity.Run, error)
	GetRunRequestStats(runID string) ([]entity.RequestStat, error)
	CreateRun(run *entity.Run) error
	UpdateRun(run *entity.Run) error
	CreateRequestStats(stats []entity.RequestStat) error
	CountRuns() (int64, error)
}

type TimeSeriesRepository interface {
	GetRunHistory(runID string) ([]entity.HistoryData, error)
	HasHistory(runID string) (bool, error)
	CreateHistory(runID string, history []entity.HistoryData) error
}
