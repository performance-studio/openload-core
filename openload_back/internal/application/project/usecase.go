package project

import (
	"encoding/json"
	"regexp"
	"strings"

	domproj "openload-backend/internal/domain/project"
)

var iidPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9\-]*[a-z0-9]$|^[a-z0-9]$`)

type Usecase struct {
	repo domproj.Repository
}

func New(repo domproj.Repository) *Usecase {
	return &Usecase{repo: repo}
}

func (u *Usecase) ListProjects() ([]domproj.Project, error) {
	projects, err := u.repo.ListProjects()
	if err != nil {
		return nil, err
	}
	for i := range projects {
		u.parseProjectJSON(&projects[i])
	}
	return projects, nil
}

func (u *Usecase) ListProjectsPaginated(page, pageSize int) ([]domproj.Project, int64, error) {
	projects, total, err := u.repo.ListProjectsPaginated(page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	for i := range projects {
		u.parseProjectJSON(&projects[i])
	}
	return projects, total, nil
}

func (u *Usecase) GetProject(iid string) (*domproj.Project, error) {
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

func (u *Usecase) CreateProject(req CreateProjectRequest) (*domproj.Project, error) {
	if err := validateIID(req.IID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.Name) == "" {
		return nil, domproj.ValidationError{Detail: "name is required"}
	}

	project := &domproj.Project{
		IID:         req.IID,
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
	}

	if req.Meta != nil {
		metaBytes, err := json.Marshal(req.Meta)
		if err != nil {
			return nil, domproj.ValidationError{Detail: "invalid meta format"}
		}
		project.MetaJSON = string(metaBytes)
	}

	if err := u.repo.CreateProject(project); err != nil {
		if isDuplicateError(err) {
			return nil, domproj.ValidationError{Detail: "project with this iid already exists"}
		}
		return nil, err
	}

	u.parseProjectJSON(project)
	return project, nil
}

func (u *Usecase) UpdateProject(iid string, req UpdateProjectRequest) (*domproj.Project, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, domproj.ValidationError{Detail: "name is required"}
	}

	if req.IID != "" && req.IID != iid {
		if err := validateIID(req.IID); err != nil {
			return nil, err
		}
	}

	project := &domproj.Project{
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
	}

	if req.IID != "" {
		project.IID = req.IID
	}

	if req.Meta != nil {
		metaBytes, err := json.Marshal(req.Meta)
		if err != nil {
			return nil, domproj.ValidationError{Detail: "invalid meta format"}
		}
		project.MetaJSON = string(metaBytes)
	}

	updated, err := u.repo.UpdateProject(iid, project)
	if err != nil {
		if isDuplicateError(err) {
			return nil, domproj.ValidationError{Detail: "project with this iid already exists"}
		}
		return nil, err
	}

	u.parseProjectJSON(updated)
	return updated, nil
}

func (u *Usecase) DeleteProject(iid string) error {
	return u.repo.DeleteProject(iid)
}

func (u *Usecase) ListServices(projectIID string) ([]domproj.Service, error) {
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

func (u *Usecase) ListServicesPaginated(projectIID string, page, pageSize int) ([]domproj.Service, int64, error) {
	project, err := u.repo.GetProject(projectIID)
	if err != nil {
		return nil, 0, err
	}
	services, total, err := u.repo.ListServicesPaginated(project.ID, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	for i := range services {
		u.parseServiceJSON(&services[i])
	}
	return services, total, nil
}

func (u *Usecase) GetService(projectIID, serviceIID string) (*domproj.Service, error) {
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

func (u *Usecase) CreateService(projectIID string, req CreateServiceRequest) (*domproj.Service, error) {
	project, err := u.repo.GetProject(projectIID)
	if err != nil {
		return nil, err
	}

	if err := validateIID(req.IID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.Name) == "" {
		return nil, domproj.ValidationError{Detail: "name is required"}
	}

	validProtocols := map[string]bool{"http": true, "grpc": true, "both": true}
	if !validProtocols[req.Protocol] {
		return nil, domproj.ValidationError{Detail: "protocol must be http, grpc, or both"}
	}

	service := &domproj.Service{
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
			return nil, domproj.ValidationError{Detail: "invalid http_urls format"}
		}
		service.HTTPURLsJSON = string(b)
	}
	if len(req.GRPCMethods) > 0 {
		b, err := json.Marshal(req.GRPCMethods)
		if err != nil {
			return nil, domproj.ValidationError{Detail: "invalid grpc_methods format"}
		}
		service.GRPCMethodsJSON = string(b)
	}

	if err := u.repo.CreateService(service); err != nil {
		if isDuplicateError(err) {
			return nil, domproj.ValidationError{Detail: "service with this iid already exists in project"}
		}
		return nil, err
	}

	u.parseServiceJSON(service)
	return service, nil
}

func (u *Usecase) UpdateService(projectIID, serviceIID string, req UpdateServiceRequest) (*domproj.Service, error) {
	project, err := u.repo.GetProject(projectIID)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(req.Name) == "" {
		return nil, domproj.ValidationError{Detail: "name is required"}
	}

	validProtocols := map[string]bool{"http": true, "grpc": true, "both": true}
	if !validProtocols[req.Protocol] {
		return nil, domproj.ValidationError{Detail: "protocol must be http, grpc, or both"}
	}

	if req.IID != "" && req.IID != serviceIID {
		if err := validateIID(req.IID); err != nil {
			return nil, err
		}
	}

	service := &domproj.Service{
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
		Protocol:    req.Protocol,
		HTTPBaseURL: strings.TrimSpace(req.HTTPBaseURL),
		GRPCBaseURL: strings.TrimSpace(req.GRPCBaseURL),
	}

	if req.IID != "" {
		service.IID = req.IID
	}

	if len(req.HTTPURLs) > 0 {
		b, err := json.Marshal(req.HTTPURLs)
		if err != nil {
			return nil, domproj.ValidationError{Detail: "invalid http_urls format"}
		}
		service.HTTPURLsJSON = string(b)
	}
	if len(req.GRPCMethods) > 0 {
		b, err := json.Marshal(req.GRPCMethods)
		if err != nil {
			return nil, domproj.ValidationError{Detail: "invalid grpc_methods format"}
		}
		service.GRPCMethodsJSON = string(b)
	}

	updated, err := u.repo.UpdateService(project.ID, serviceIID, service)
	if err != nil {
		if isDuplicateError(err) {
			return nil, domproj.ValidationError{Detail: "service with this iid already exists in project"}
		}
		return nil, err
	}

	u.parseServiceJSON(updated)
	return updated, nil
}

func (u *Usecase) DeleteService(projectIID, serviceIID string) error {
	project, err := u.repo.GetProject(projectIID)
	if err != nil {
		return err
	}
	return u.repo.DeleteService(project.ID, serviceIID)
}

func (u *Usecase) parseProjectJSON(p *domproj.Project) {
	if p.MetaJSON != "" {
		var meta any
		if err := json.Unmarshal([]byte(p.MetaJSON), &meta); err == nil {
			p.Meta = meta
		}
	}
}

func (u *Usecase) parseServiceJSON(s *domproj.Service) {
	if s.HTTPURLsJSON != "" {
		var urls []HTTPURLDefinition
		if err := json.Unmarshal([]byte(s.HTTPURLsJSON), &urls); err == nil {
			s.HTTPURLs = urls
		}
	}
	if s.GRPCMethodsJSON != "" {
		var methods []GRPCMethodDef
		if err := json.Unmarshal([]byte(s.GRPCMethodsJSON), &methods); err == nil {
			s.GRPCMethods = methods
		}
	}
}

func validateIID(iid string) error {
	if strings.TrimSpace(iid) == "" {
		return domproj.ValidationError{Detail: "iid is required"}
	}
	if !iidPattern.MatchString(iid) {
		return domproj.ValidationError{Detail: "iid must contain only lowercase letters, digits, and hyphens, and must start/end with a letter or digit"}
	}
	return nil
}

func isDuplicateError(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate") || strings.Contains(msg, "unique")
}
