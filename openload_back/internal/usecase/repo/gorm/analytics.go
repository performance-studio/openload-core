package gormrepo

import (
	"errors"

	"openload-backend/internal/entity"

	"gorm.io/gorm"
)

type AnalyticsRepository struct {
	db *gorm.DB
}

func NewAnalytics(db *gorm.DB) *AnalyticsRepository {
	return &AnalyticsRepository{db: db}
}

func (r *AnalyticsRepository) ListRuns() ([]entity.Run, error) {
	var runs []entity.Run
	if err := r.db.Order("id desc").Find(&runs).Error; err != nil {
		return nil, err
	}

	return runs, nil
}

func (r *AnalyticsRepository) GetRun(runID string) (*entity.Run, error) {
	var run entity.Run
	if err := r.db.Preload("RequestStats").Where("run_id = ?", runID).First(&run).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, entity.ErrRunNotFound
		}
		return nil, err
	}

	return &run, nil
}

func (r *AnalyticsRepository) GetRunRequestStats(runID string) ([]entity.RequestStat, error) {
	runPrimaryID, err := r.findRunID(runID)
	if err != nil {
		return nil, err
	}

	var stats []entity.RequestStat
	if err := r.db.Where("run_id = ?", runPrimaryID).Order("id asc").Find(&stats).Error; err != nil {
		return nil, err
	}

	return stats, nil
}

func (r *AnalyticsRepository) CreateRun(run *entity.Run) error {
	return r.db.Create(run).Error
}

func (r *AnalyticsRepository) UpdateRun(run *entity.Run) error {
	return r.db.Omit("RequestStats", "History").Save(run).Error
}

func (r *AnalyticsRepository) CreateRequestStats(stats []entity.RequestStat) error {
	if len(stats) == 0 {
		return nil
	}

	return r.db.Create(&stats).Error
}

func (r *AnalyticsRepository) CountRuns() (int64, error) {
	var count int64
	if err := r.db.Model(&entity.Run{}).Count(&count).Error; err != nil {
		return 0, err
	}

	return count, nil
}

func (r *AnalyticsRepository) findRunID(runID string) (uint, error) {
	var run entity.Run
	if err := r.db.Select("id").Where("run_id = ?", runID).First(&run).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, entity.ErrRunNotFound
		}
		return 0, err
	}

	return run.ID, nil
}
