package usecase

import (
	"encoding/json"
	"regexp"
	"strings"

	"openload-backend/internal/entity"
)

var iidPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9\-]*[a-z0-9]$|^[a-z0-9]$`)

type ProjectUsecase struct {
	repo ProjectRepository
}

func NewProject(repo ProjectRepository) *ProjectUsecase {
	return &ProjectUsecase{repo: repo}
}

func (u *ProjectUsecase) ListProjects() ([]entity.Project, error) {
	projects, err := u.repo.ListProjects()
	if err != nil {
		return nil, err
	}
	for i := range projects {
		u.parseProjectJSON(&projects[i])
	}
	return projects, nil
}

func (u *ProjectUsecase) GetProject(iid string) (*entity.Project, error) {
	project, err := u.repo.GetProject(iid)
	if err != nil {
		return nil, err
	}
	u.parseProjectJSON(project)
	for i := range project.Services {
		u.parseServiceJSON(&project.Services[i])
	}
	return project, nil
}

func (u *ProjectUsecase) CreateProject(req entity.CreateProjectRequest) (*entity.Project, error) {
	if err := validateIID(req.IID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.Name) == "" {
		return nil, entity.ValidationError{Detail: "name is required"}
	}

	project := &entity.Project{
		IID:         req.IID,
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
	}

	if req.Meta != nil {
		metaBytes, err := json.Marshal(req.Meta)
		if err != nil {
			return nil, entity.ValidationError{Detail: "invalid meta format"}
		}
		project.MetaJSON = string(metaBytes)
	}

	if err := u.repo.CreateProject(project); err != nil {
		if isDuplicateError(err) {
			return nil, entity.ValidationError{Detail: "project with this iid already exists"}
		}
		return nil, err
	}

	u.parseProjectJSON(project)
	return project, nil
}

func (u *ProjectUsecase) UpdateProject(iid string, req entity.UpdateProjectRequest) (*entity.Project, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, entity.ValidationError{Detail: "name is required"}
	}

	// Validate new IID if provided
	if req.IID != "" && req.IID != iid {
		if err := validateIID(req.IID); err != nil {
			return nil, err
		}
	}

	project := &entity.Project{
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
	}

	// Update IID if provided
	if req.IID != "" {
		project.IID = req.IID
	}

	if req.Meta != nil {
		metaBytes, err := json.Marshal(req.Meta)
		if err != nil {
			return nil, entity.ValidationError{Detail: "invalid meta format"}
		}
		project.MetaJSON = string(metaBytes)
	}

	updated, err := u.repo.UpdateProject(iid, project)
	if err != nil {
		if isDuplicateError(err) {
			return nil, entity.ValidationError{Detail: "project with this iid already exists"}
		}
		return nil, err
	}

	u.parseProjectJSON(updated)
	return updated, nil
}

func (u *ProjectUsecase) DeleteProject(iid string) error {
	return u.repo.DeleteProject(iid)
}

func (u *ProjectUsecase) ListServices(projectIID string) ([]entity.Service, error) {
	project, err := u.repo.GetProject(projectIID)
	if err != nil {
		return nil, err
	}
	services, err := u.repo.ListServices(project.ID)
	if err != nil {
		return nil, err
	}
	for i := range services {
		u.parseServiceJSON(&services[i])
	}
	return services, nil
}

func (u *ProjectUsecase) GetService(projectIID, serviceIID string) (*entity.Service, error) {
	project, err := u.repo.GetProject(projectIID)
	if err != nil {
		return nil, err
	}
	service, err := u.repo.GetService(project.ID, serviceIID)
	if err != nil {
		return nil, err
	}
	u.parseServiceJSON(service)
	return service, nil
}

func (u *ProjectUsecase) CreateService(projectIID string, req entity.CreateServiceRequest) (*entity.Service, error) {
	project, err := u.repo.GetProject(projectIID)
	if err != nil {
		return nil, err
	}

	if err := validateIID(req.IID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.Name) == "" {
		return nil, entity.ValidationError{Detail: "name is required"}
	}

	validProtocols := map[string]bool{"http": true, "grpc": true, "both": true}
	if !validProtocols[req.Protocol] {
		return nil, entity.ValidationError{Detail: "protocol must be http, grpc, or both"}
	}

	service := &entity.Service{
		ProjectID:   project.ID,
		IID:         req.IID,
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
		Protocol:    req.Protocol,
		HTTPBaseURL: strings.TrimSpace(req.HTTPBaseURL),
		GRPCBaseURL: strings.TrimSpace(req.GRPCBaseURL),
	}

	if len(req.HTTPURLs) > 0 {
		b, err := json.Marshal(req.HTTPURLs)
		if err != nil {
			return nil, entity.ValidationError{Detail: "invalid http_urls format"}
		}
		service.HTTPURLsJSON = string(b)
	}
	if len(req.GRPCMethods) > 0 {
		b, err := json.Marshal(req.GRPCMethods)
		if err != nil {
			return nil, entity.ValidationError{Detail: "invalid grpc_methods format"}
		}
		service.GRPCMethodsJSON = string(b)
	}

	if err := u.repo.CreateService(service); err != nil {
		if isDuplicateError(err) {
			return nil, entity.ValidationError{Detail: "service with this iid already exists in project"}
		}
		return nil, err
	}

	u.parseServiceJSON(service)
	return service, nil
}

func (u *ProjectUsecase) UpdateService(projectIID, serviceIID string, req entity.UpdateServiceRequest) (*entity.Service, error) {
	project, err := u.repo.GetProject(projectIID)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(req.Name) == "" {
		return nil, entity.ValidationError{Detail: "name is required"}
	}

	validProtocols := map[string]bool{"http": true, "grpc": true, "both": true}
	if !validProtocols[req.Protocol] {
		return nil, entity.ValidationError{Detail: "protocol must be http, grpc, or both"}
	}

	// Validate new IID if provided
	if req.IID != "" && req.IID != serviceIID {
		if err := validateIID(req.IID); err != nil {
			return nil, err
		}
	}

	service := &entity.Service{
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
		Protocol:    req.Protocol,
		HTTPBaseURL: strings.TrimSpace(req.HTTPBaseURL),
		GRPCBaseURL: strings.TrimSpace(req.GRPCBaseURL),
	}

	// Update IID if provided
	if req.IID != "" {
		service.IID = req.IID
	}

	if len(req.HTTPURLs) > 0 {
		b, err := json.Marshal(req.HTTPURLs)
		if err != nil {
			return nil, entity.ValidationError{Detail: "invalid http_urls format"}
		}
		service.HTTPURLsJSON = string(b)
	}
	if len(req.GRPCMethods) > 0 {
		b, err := json.Marshal(req.GRPCMethods)
		if err != nil {
			return nil, entity.ValidationError{Detail: "invalid grpc_methods format"}
		}
		service.GRPCMethodsJSON = string(b)
	}

	updated, err := u.repo.UpdateService(project.ID, serviceIID, service)
	if err != nil {
		if isDuplicateError(err) {
			return nil, entity.ValidationError{Detail: "service with this iid already exists in project"}
		}
		return nil, err
	}

	u.parseServiceJSON(updated)
	return updated, nil
}

func (u *ProjectUsecase) DeleteService(projectIID, serviceIID string) error {
	project, err := u.repo.GetProject(projectIID)
	if err != nil {
		return err
	}
	return u.repo.DeleteService(project.ID, serviceIID)
}

func (u *ProjectUsecase) parseProjectJSON(p *entity.Project) {
	if p.MetaJSON != "" {
		var meta any
		if err := json.Unmarshal([]byte(p.MetaJSON), &meta); err == nil {
			p.Meta = meta
		}
	}
}

func (u *ProjectUsecase) parseServiceJSON(s *entity.Service) {
	if s.HTTPURLsJSON != "" {
		var urls []entity.HTTPURLDefinition
		if err := json.Unmarshal([]byte(s.HTTPURLsJSON), &urls); err == nil {
			s.HTTPURLs = urls
		}
	}
	if s.GRPCMethodsJSON != "" {
		var methods []entity.GRPCMethodDef
		if err := json.Unmarshal([]byte(s.GRPCMethodsJSON), &methods); err == nil {
			s.GRPCMethods = methods
		}
	}
}

func validateIID(iid string) error {
	if strings.TrimSpace(iid) == "" {
		return entity.ValidationError{Detail: "iid is required"}
	}
	if !iidPattern.MatchString(iid) {
		return entity.ValidationError{Detail: "iid must contain only lowercase letters, digits, and hyphens, and must start/end with a letter or digit"}
	}
	return nil
}

func isDuplicateError(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate") || strings.Contains(msg, "unique")
}
