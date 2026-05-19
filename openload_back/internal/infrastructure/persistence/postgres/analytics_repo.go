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

// batchPopulateProjectServiceIID resolves project/service IIDs for a slice of runs in 2 queries.
func (r *AnalyticsRepository) batchPopulateProjectServiceIID(runs []domanalytics.Run) {
	type iidRow struct {
		ID  uint
		IID string
	}

	// Collect unique project and service IDs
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
	return r.db.Create(run).Error
}

func (r *AnalyticsRepository) UpdateRun(run *domanalytics.Run) error {
	return r.db.Omit("RequestStats", "History").Save(run).Error
}

func (r *AnalyticsRepository) DeleteRun(runID string) error {
	if err := r.db.Where("run_id = (SELECT id FROM runs WHERE run_id = ?)", runID).Delete(&domanalytics.RequestStat{}).Error; err != nil {
		return err
	}
	return r.db.Where("run_id = ?", runID).Delete(&domanalytics.Run{}).Error
}

func (r *AnalyticsRepository) DeleteRunsByScheduledRunID(scheduledRunID string) ([]string, error) {
	var runIDs []string
	if err := r.db.Model(&domanalytics.Run{}).
		Where("scheduled_run_id = ?", scheduledRunID).
		Pluck("run_id", &runIDs).Error; err != nil {
		return nil, err
	}
	if len(runIDs) == 0 {
		return nil, nil
	}
	// Bulk delete request_stats then runs in two queries instead of 2*N.
	if err := r.db.Where("run_id IN (SELECT id FROM runs WHERE scheduled_run_id = ?)", scheduledRunID).
		Delete(&domanalytics.RequestStat{}).Error; err != nil {
		return nil, err
	}
	if err := r.db.Where("scheduled_run_id = ?", scheduledRunID).Delete(&domanalytics.Run{}).Error; err != nil {
		return nil, err
	}
	return runIDs, nil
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
		q = q.Where("UPPER(status) = UPPER(?)", filter.Status)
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
