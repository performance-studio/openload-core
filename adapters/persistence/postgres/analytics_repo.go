package postgres

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	domanalytics "openload-backend/core/analytics"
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
	r.populateProjectServiceIID(&run)
	return &run, nil
}

func (r *AnalyticsRepository) GetRunByClientRequestID(clientRequestID string) (*domanalytics.Run, error) {
	var run domanalytics.Run
	if err := r.db.Where("client_request_id = ?", clientRequestID).First(&run).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domanalytics.ErrRunNotFound
		}
		return nil, err
	}
	r.populateProjectServiceIID(&run)
	return &run, nil
}

func (r *AnalyticsRepository) ListRunsByIDs(runIDs []string) ([]domanalytics.Run, error) {
	if len(runIDs) == 0 {
		return nil, nil
	}
	var runs []domanalytics.Run
	if err := r.db.Where("run_id IN ?", runIDs).Find(&runs).Error; err != nil {
		return nil, err
	}
	r.batchPopulateProjectServiceIID(runs)
	return runs, nil
}

func (r *AnalyticsRepository) batchPopulateProjectServiceIID(runs []domanalytics.Run) {
	type iidRow struct {
		ID  uint
		IID string
	}

	projectIDs := make([]uint, 0, len(runs))
	serviceIDs := make([]uint, 0, len(runs))
	for _, run := range runs {
		if run.ProjectID != nil {
			projectIDs = append(projectIDs, *run.ProjectID)
		}
		if run.ServiceID != nil {
			serviceIDs = append(serviceIDs, *run.ServiceID)
		}
	}

	projectIIDs := make(map[uint]string)
	if len(projectIDs) > 0 {
		var rows []iidRow
		r.db.Table("projects").Select("id, iid").Where("id IN ?", projectIDs).Scan(&rows)
		for _, row := range rows {
			projectIIDs[row.ID] = row.IID
		}
	}

	serviceIIDs := make(map[uint]string)
	if len(serviceIDs) > 0 {
		var rows []iidRow
		r.db.Table("services").Select("id, iid").Where("id IN ?", serviceIDs).Scan(&rows)
		for _, row := range rows {
			serviceIIDs[row.ID] = row.IID
		}
	}

	for i := range runs {
		if runs[i].ProjectID != nil {
			runs[i].ProjectIID = projectIIDs[*runs[i].ProjectID]
		}
		if runs[i].ServiceID != nil {
			runs[i].ServiceIID = serviceIIDs[*runs[i].ServiceID]
		}
	}
}

func (r *AnalyticsRepository) ListRunIDsInRange(fromID, toID string) ([]string, error) {
	var runIDs []string
	if err := r.db.Model(&domanalytics.Run{}).
		Where("run_id BETWEEN ? AND ?", fromID, toID).
		Order("run_id ASC").
		Pluck("run_id", &runIDs).Error; err != nil {
		return nil, err
	}
	return runIDs, nil
}

func (r *AnalyticsRepository) GetRequestStatsByPrimaryIDs(primaryIDs []uint) (map[uint][]domanalytics.RequestStat, error) {
	if len(primaryIDs) == 0 {
		return nil, nil
	}
	var stats []domanalytics.RequestStat
	if err := r.db.Where("run_id IN ?", primaryIDs).Order("id asc").Find(&stats).Error; err != nil {
		return nil, err
	}
	out := make(map[uint][]domanalytics.RequestStat, len(primaryIDs))
	for _, s := range stats {
		out[s.RunID] = append(out[s.RunID], s)
	}
	return out, nil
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
	return r.db.Transaction(func(tx *gorm.DB) error {
		return tx.Create(run).Error
	})
}

func (r *AnalyticsRepository) UpdateRun(run *domanalytics.Run) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		return tx.Omit("RequestStats", "History").Save(run).Error
	})
}

func (r *AnalyticsRepository) CreateRequestStats(stats []domanalytics.RequestStat) error {
	if len(stats) == 0 {
		return nil
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		return tx.Create(&stats).Error
	})
}

// DeleteRun removes a run and all its request_stats atomically.
func (r *AnalyticsRepository) DeleteRun(runID string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("run_id = (SELECT id FROM runs WHERE run_id = ?)", runID).
			Delete(&domanalytics.RequestStat{}).Error; err != nil {
			return err
		}
		return tx.Where("run_id = ?", runID).Delete(&domanalytics.Run{}).Error
	})
}

// DeleteRunsByScheduledRunID bulk-deletes all runs for a scheduled run atomically and returns
// their string run_ids (needed for ClickHouse cleanup by the caller).
func (r *AnalyticsRepository) DeleteRunsByScheduledRunID(scheduledRunID string) ([]string, error) {
	var runIDs []string
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&domanalytics.Run{}).
			Where("scheduled_run_id = ?", scheduledRunID).
			Pluck("run_id", &runIDs).Error; err != nil {
			return err
		}
		if len(runIDs) == 0 {
			return nil
		}
		if err := tx.Where("run_id IN (SELECT id FROM runs WHERE scheduled_run_id = ?)", scheduledRunID).
			Delete(&domanalytics.RequestStat{}).Error; err != nil {
			return err
		}
		return tx.Where("scheduled_run_id = ?", scheduledRunID).Delete(&domanalytics.Run{}).Error
	})
	if err != nil {
		return nil, err
	}
	return runIDs, nil
}

func (r *AnalyticsRepository) GetRunsByScheduledRunIDPaginated(scheduledRunID string, page, pageSize int) ([]string, int, error) {
	var total int64
	if err := r.db.Model(&domanalytics.Run{}).
		Where("scheduled_run_id = ?", scheduledRunID).
		Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	var runIDs []string
	if err := r.db.Model(&domanalytics.Run{}).
		Where("scheduled_run_id = ?", scheduledRunID).
		Order("id desc").
		Offset(offset).Limit(pageSize).
		Pluck("run_id", &runIDs).Error; err != nil {
		return nil, 0, err
	}
	return runIDs, int(total), nil
}

func (r *AnalyticsRepository) ListRunsPaginated(filter domanalytics.RunFilter) (*domanalytics.PaginatedRuns, error) {
	var runs []domanalytics.Run
	var total int64

	q := r.db.Model(&domanalytics.Run{})

	if filter.Search != "" {
		q = q.Where("LOWER(name) LIKE LOWER(?)", "%"+filter.Search+"%")
	}
	if filter.Status != "" {
		q = q.Where("status = ?", strings.ToUpper(filter.Status))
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
	if filter.Kind != "" {
		q = q.Where("kind = ?", filter.Kind)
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

func (r *AnalyticsRepository) CountRunsByStatus(status string) (int64, error) {
	var count int64
	if err := r.db.Model(&domanalytics.Run{}).Where("status = ?", status).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

var terminalStatuses = []string{
	domanalytics.RunStatusCompleted,
	domanalytics.RunStatusCompletedWithErrors,
	domanalytics.RunStatusFailed,
	domanalytics.RunStatusStopped,
}

// ListRunIDsEligibleForArchival returns run_ids of terminal, non-archived runs
// for the given project/service. Either IID may be empty to skip that filter.
func (r *AnalyticsRepository) ListRunIDsEligibleForArchival(projectIID, serviceIID string) ([]string, error) {
	q := r.db.Model(&domanalytics.Run{}).
		Where("status IN ?", terminalStatuses).
		Where("archived_at IS NULL")
	if projectIID != "" {
		q = q.Where("project_id IN (SELECT id FROM projects WHERE iid = ?)", projectIID)
	}
	if serviceIID != "" {
		q = q.Where("service_id IN (SELECT id FROM services WHERE iid = ?)", serviceIID)
	}
	var runIDs []string
	return runIDs, q.Pluck("run_id", &runIDs).Error
}

// ListRunIDsForRetention returns run_ids of terminal, non-archived runs whose
// ended_at is before cutoff — used by the retention scheduler.
func (r *AnalyticsRepository) ListRunIDsForRetention(cutoff time.Time) ([]string, error) {
	var runIDs []string
	return runIDs, r.db.Model(&domanalytics.Run{}).
		Where("status IN ?", terminalStatuses).
		Where("archived_at IS NULL").
		Where("ended_at IS NOT NULL").
		Where("ended_at < ?", cutoff).
		Pluck("run_id", &runIDs).Error
}

// ListRunIDsForPurge returns run_ids of archived runs whose archived_at is
// before cutoff — used by the max-retention purge pass.
func (r *AnalyticsRepository) ListRunIDsForPurge(cutoff time.Time) ([]string, error) {
	var runIDs []string
	return runIDs, r.db.Model(&domanalytics.Run{}).
		Where("archived_at IS NOT NULL").
		Where("archived_at < ?", cutoff).
		Pluck("run_id", &runIDs).Error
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
