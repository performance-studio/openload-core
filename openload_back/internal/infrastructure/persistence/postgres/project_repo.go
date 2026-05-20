package postgres

import (
	"errors"

	domproj "openload-backend/internal/domain/project"
	"gorm.io/gorm"
)

type ProjectRepository struct {
	db *gorm.DB
}

func NewProjectRepository(db *gorm.DB) *ProjectRepository {
	return &ProjectRepository{db: db}
}

func (r *ProjectRepository) ListProjects() ([]domproj.Project, error) {
	var projects []domproj.Project
	if err := r.db.Preload("Services").Order("id desc").Find(&projects).Error; err != nil {
		return nil, err
	}
	return projects, nil
}

func (r *ProjectRepository) GetProject(iid string) (*domproj.Project, error) {
	var project domproj.Project
	if err := r.db.Preload("Services").Where("iid = ?", iid).First(&project).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domproj.ErrNotFound
		}
		return nil, err
	}
	return &project, nil
}

func (r *ProjectRepository) CreateProject(project *domproj.Project) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		return tx.Create(project).Error
	})
}

func (r *ProjectRepository) UpdateProject(iid string, updates *domproj.Project) (*domproj.Project, error) {
	var result *domproj.Project
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var project domproj.Project
		if err := tx.Where("iid = ?", iid).First(&project).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return domproj.ErrNotFound
			}
			return err
		}

		fields := map[string]interface{}{
			"name":        updates.Name,
			"description": updates.Description,
			"meta_json":   updates.MetaJSON,
		}
		if updates.IID != "" {
			fields["iid"] = updates.IID
		}
		if err := tx.Model(&project).Updates(fields).Error; err != nil {
			return err
		}

		if err := tx.Where("id = ?", project.ID).First(&project).Error; err != nil {
			return err
		}
		result = &project
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (r *ProjectRepository) DeleteProject(iid string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		res := tx.Where("iid = ?", iid).Delete(&domproj.Project{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return domproj.ErrNotFound
		}
		return nil
	})
}

func (r *ProjectRepository) ListProjectsPaginated(page, pageSize int) ([]domproj.Project, int64, error) {
	var projects []domproj.Project
	var total int64

	if err := r.db.Model(&domproj.Project{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	if err := r.db.Preload("Services").Order("id desc").Offset(offset).Limit(pageSize).Find(&projects).Error; err != nil {
		return nil, 0, err
	}
	return projects, total, nil
}

func (r *ProjectRepository) ListServices(projectID uint) ([]domproj.Service, error) {
	var services []domproj.Service
	if err := r.db.Where("project_id = ?", projectID).Order("id asc").Find(&services).Error; err != nil {
		return nil, err
	}
	return services, nil
}

func (r *ProjectRepository) ListServicesPaginated(projectID uint, page, pageSize int) ([]domproj.Service, int64, error) {
	var services []domproj.Service
	var total int64

	if err := r.db.Model(&domproj.Service{}).Where("project_id = ?", projectID).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	if err := r.db.Where("project_id = ?", projectID).Order("id asc").Offset(offset).Limit(pageSize).Find(&services).Error; err != nil {
		return nil, 0, err
	}
	return services, total, nil
}

func (r *ProjectRepository) GetService(projectID uint, iid string) (*domproj.Service, error) {
	var service domproj.Service
	if err := r.db.Where("project_id = ? AND iid = ?", projectID, iid).First(&service).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domproj.ErrServiceNotFound
		}
		return nil, err
	}
	return &service, nil
}

func (r *ProjectRepository) CreateService(service *domproj.Service) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		return tx.Create(service).Error
	})
}

func (r *ProjectRepository) UpdateService(projectID uint, serviceIID string, updates *domproj.Service) (*domproj.Service, error) {
	var result *domproj.Service
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var service domproj.Service
		if err := tx.Where("project_id = ? AND iid = ?", projectID, serviceIID).First(&service).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return domproj.ErrServiceNotFound
			}
			return err
		}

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
		if err := tx.Model(&service).Updates(fields).Error; err != nil {
			return err
		}

		if err := tx.Where("id = ?", service.ID).First(&service).Error; err != nil {
			return err
		}
		result = &service
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (r *ProjectRepository) DeleteService(projectID uint, serviceIID string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		res := tx.Where("project_id = ? AND iid = ?", projectID, serviceIID).Delete(&domproj.Service{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return domproj.ErrServiceNotFound
		}
		return nil
	})
}
