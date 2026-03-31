package gormrepo

import (
	"errors"

	"openload-backend/internal/entity"

	"gorm.io/gorm"
)

type ProjectRepository struct {
	db *gorm.DB
}

func NewProject(db *gorm.DB) *ProjectRepository {
	return &ProjectRepository{db: db}
}

func (r *ProjectRepository) ListProjects() ([]entity.Project, error) {
	var projects []entity.Project
	if err := r.db.Preload("Services").Order("id desc").Find(&projects).Error; err != nil {
		return nil, err
	}
	return projects, nil
}

func (r *ProjectRepository) GetProject(iid string) (*entity.Project, error) {
	var project entity.Project
	if err := r.db.Preload("Services").Where("iid = ?", iid).First(&project).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, entity.ErrProjectNotFound
		}
		return nil, err
	}
	return &project, nil
}

func (r *ProjectRepository) CreateProject(project *entity.Project) error {
	return r.db.Create(project).Error
}

func (r *ProjectRepository) UpdateProject(iid string, updates *entity.Project) (*entity.Project, error) {
	var project entity.Project
	if err := r.db.Where("iid = ?", iid).First(&project).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, entity.ErrProjectNotFound
		}
		return nil, err
	}

	// Update only specific fields
	fields := map[string]interface{}{
		"name":        updates.Name,
		"description": updates.Description,
		"meta_json":   updates.MetaJSON,
	}
	if updates.IID != "" {
		fields["iid"] = updates.IID
	}
	if err := r.db.Model(&project).Updates(fields).Error; err != nil {
		return nil, err
	}

	// Reload to get the updated record (IID may have changed)
	if err := r.db.Where("id = ?", project.ID).First(&project).Error; err != nil {
		return nil, err
	}

	return &project, nil
}

func (r *ProjectRepository) DeleteProject(iid string) error {
	result := r.db.Where("iid = ?", iid).Delete(&entity.Project{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return entity.ErrProjectNotFound
	}
	return nil
}

func (r *ProjectRepository) ListServices(projectID uint) ([]entity.Service, error) {
	var services []entity.Service
	if err := r.db.Where("project_id = ?", projectID).Order("id asc").Find(&services).Error; err != nil {
		return nil, err
	}
	return services, nil
}

func (r *ProjectRepository) GetService(projectID uint, iid string) (*entity.Service, error) {
	var service entity.Service
	if err := r.db.Where("project_id = ? AND iid = ?", projectID, iid).First(&service).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, entity.ErrServiceNotFound
		}
		return nil, err
	}
	return &service, nil
}

func (r *ProjectRepository) CreateService(service *entity.Service) error {
	return r.db.Create(service).Error
}

func (r *ProjectRepository) UpdateService(projectID uint, serviceIID string, updates *entity.Service) (*entity.Service, error) {
	var service entity.Service
	if err := r.db.Where("project_id = ? AND iid = ?", projectID, serviceIID).First(&service).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, entity.ErrServiceNotFound
		}
		return nil, err
	}

	// Update only specific fields
	fields := map[string]interface{}{
		"name":              updates.Name,
		"description":       updates.Description,
		"protocol":          updates.Protocol,
		"http_base_url":     updates.HTTPBaseURL,
		"grpc_base_url":     updates.GRPCBaseURL,
		"http_urls_json":    updates.HTTPURLsJSON,
		"grpc_methods_json": updates.GRPCMethodsJSON,
	}
	if updates.IID != "" {
		fields["iid"] = updates.IID
	}
	if err := r.db.Model(&service).Updates(fields).Error; err != nil {
		return nil, err
	}

	// Reload to get the updated record (IID may have changed)
	if err := r.db.Where("id = ?", service.ID).First(&service).Error; err != nil {
		return nil, err
	}

	return &service, nil
}

func (r *ProjectRepository) DeleteService(projectID uint, serviceIID string) error {
	result := r.db.Where("project_id = ? AND iid = ?", projectID, serviceIID).Delete(&entity.Service{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return entity.ErrServiceNotFound
	}
	return nil
}
