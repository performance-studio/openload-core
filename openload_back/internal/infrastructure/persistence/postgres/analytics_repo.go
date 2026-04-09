package postgres

import (
	"errors"

	domanalytics "openload-backend/internal/domain/analytics"
	"gorm.io/gorm"
)

type AnalyticsRepository struct {
	db *gorm.DB
}

func NewAnalyticsRepository(db *gorm.DB) *AnalyticsRepository {
	return &AnalyticsRepository{db: db}
}

func (r *AnalyticsRepository) ListRuns() ([]domanalytics.Run, error) {
	var runs []domanalytics.Run
	if err := r.db.Order("id desc").Find(&runs).Error; err != nil {
		return nil, err
	}
	// Populate ProjectIID and ServiceIID for each run
	for i := range runs {
		r.populateProjectServiceIID(&runs[i])
	}
	return runs, nil
}

func (r *AnalyticsRepository) populateProjectServiceIID(run *domanalytics.Run) {
	if run.ProjectID != nil {
		var projectIID string
		if err := r.db.Table("projects").
			Where("id = ?", *run.ProjectID).
			Select("iid").
			Scan(&projectIID).Error; err == nil {
			run.ProjectIID = projectIID
		}
	}
	if run.ServiceID != nil {
		var serviceIID string
		if err := r.db.Table("services").
			Where("id = ?", *run.ServiceID).
			Select("iid").
			Scan(&serviceIID).Error; err == nil {
			run.ServiceIID = serviceIID
		}
	}
}

func (r *AnalyticsRepository) GetRun(runID string) (*domanalytics.Run, error) {
	var run domanalytics.Run
	if err := r.db.
		Preload("RequestStats").
		Where("run_id = ?", runID).
		First(&run).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domanalytics.ErrRunNotFound
		}
		return nil, err
	}
	// Populate ProjectIID and ServiceIID
	r.populateProjectServiceIID(&run)
	return &run, nil
}

func (r *AnalyticsRepository) GetRunRequestStats(runID string) ([]domanalytics.RequestStat, error) {
	runPrimaryID, err := r.findRunID(runID)
	if err != nil {
		return nil, err
	}

	var stats []domanalytics.RequestStat
	if err := r.db.Where("run_id = ?", runPrimaryID).Order("id asc").Find(&stats).Error; err != nil {
		return nil, err
	}

	return stats, nil
}

func (r *AnalyticsRepository) CreateRun(run *domanalytics.Run) error {
	return r.db.Create(run).Error
}

func (r *AnalyticsRepository) UpdateRun(run *domanalytics.Run) error {
	return r.db.Omit("RequestStats", "History").Save(run).Error
}

func (r *AnalyticsRepository) DeleteRun(runID string) error {
	// Delete request stats first
	if err := r.db.Where("run_id = (SELECT id FROM runs WHERE run_id = ?)", runID).Delete(&domanalytics.RequestStat{}).Error; err != nil {
		return err
	}
	// Delete the run itself (will cascade delete by project/service due to constraints)
	return r.db.Where("run_id = ?", runID).Delete(&domanalytics.Run{}).Error
}

func (r *AnalyticsRepository) GetRunsByScheduledRunID(scheduledRunID string) ([]string, error) {
	var runIDs []string
	if err := r.db.Model(&domanalytics.Run{}).
		Where("scheduled_run_id = ?", scheduledRunID).
		Order("id desc").
		Pluck("run_id", &runIDs).Error; err != nil {
		return nil, err
	}
	return runIDs, nil
}

func (r *AnalyticsRepository) CreateRequestStats(stats []domanalytics.RequestStat) error {
	if len(stats) == 0 {
		return nil
	}
	return r.db.Create(&stats).Error
}

func (r *AnalyticsRepository) ListRunsPaginated(filter domanalytics.RunFilter) (*domanalytics.PaginatedRuns, error) {
	var runs []domanalytics.Run
	var total int64

	q := r.db.Model(&domanalytics.Run{})

	if filter.Search != "" {
		q = q.Where("LOWER(name) LIKE LOWER(?)", "%"+filter.Search+"%")
	}
	if filter.Status != "" {
		q = q.Where("status = ?", filter.Status)
	}
	if filter.ProjectIID != "" {
		q = q.Where("project_id IN (SELECT id FROM projects WHERE iid = ?)", filter.ProjectIID)
	}
	if filter.ServiceIID != "" {
		q = q.Where("service_id IN (SELECT id FROM services WHERE iid = ?)", filter.ServiceIID)
	}
	if filter.RunType == "usual" {
		q = q.Where("scheduled_run_id IS NULL")
	} else if filter.RunType == "sched" {
		q = q.Where("scheduled_run_id IS NOT NULL")
	}

	if err := q.Count(&total).Error; err != nil {
		return nil, err
	}

	sortOrder := "desc"
	if filter.SortOrder == "asc" {
		sortOrder = "asc"
	}
	orderBy := "id " + sortOrder
	switch filter.SortBy {
	case "name":
		orderBy = "name " + sortOrder
	case "status":
		orderBy = "status " + sortOrder
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	if err := q.Order(orderBy).Offset(offset).Limit(pageSize).Find(&runs).Error; err != nil {
		return nil, err
	}

	for i := range runs {
		r.populateProjectServiceIID(&runs[i])
	}

	return &domanalytics.PaginatedRuns{
		Runs:     runs,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func (r *AnalyticsRepository) CountRuns() (int64, error) {
	var count int64
	if err := r.db.Model(&domanalytics.Run{}).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (r *AnalyticsRepository) findRunID(runID string) (uint, error) {
	var run domanalytics.Run
	if err := r.db.Select("id").Where("run_id = ?", runID).First(&run).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, domanalytics.ErrRunNotFound
		}
		return 0, err
	}
	return run.ID, nil
}
