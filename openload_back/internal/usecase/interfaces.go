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

type ProjectRepository interface {
	ListProjects() ([]entity.Project, error)
	GetProject(iid string) (*entity.Project, error)
	CreateProject(project *entity.Project) error
	UpdateProject(iid string, updates *entity.Project) (*entity.Project, error)
	DeleteProject(iid string) error
	ListServices(projectID uint) ([]entity.Service, error)
	GetService(projectID uint, iid string) (*entity.Service, error)
	CreateService(service *entity.Service) error
	UpdateService(projectID uint, serviceIID string, updates *entity.Service) (*entity.Service, error)
	DeleteService(projectID uint, serviceIID string) error
}

type TimeSeriesRepository interface {
	GetRunHistory(runID string) ([]entity.HistoryData, error)
	HasHistory(runID string) (bool, error)
	CreateHistory(runID string, history []entity.HistoryData) error
}
