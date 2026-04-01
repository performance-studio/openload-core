package project

type Repository interface {
	ListProjects() ([]Project, error)
	GetProject(iid string) (*Project, error)
	CreateProject(project *Project) error
	UpdateProject(iid string, updates *Project) (*Project, error)
	DeleteProject(iid string) error
	ListServices(projectID uint) ([]Service, error)
	GetService(projectID uint, iid string) (*Service, error)
	CreateService(service *Service) error
	UpdateService(projectID uint, serviceIID string, updates *Service) (*Service, error)
	DeleteService(projectID uint, serviceIID string) error
}
