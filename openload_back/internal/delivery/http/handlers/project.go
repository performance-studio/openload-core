package handlers

import (
	appproj "openload-backend/internal/application/project"
	"github.com/gofiber/fiber/v3"
)

type ProjectHandler struct {
	usecase *appproj.Usecase
}

func NewProjectHandler(usecase *appproj.Usecase) *ProjectHandler {
	return &ProjectHandler{usecase: usecase}
}

func (h *ProjectHandler) ListProjects(c fiber.Ctx) error {
	projects, err := h.usecase.ListProjects()
	if err != nil {
		return WriteError(c, err)
	}
	return c.JSON(projects)
}

func (h *ProjectHandler) GetProject(c fiber.Ctx) error {
	project, err := h.usecase.GetProject(c.Params("project_iid"))
	if err != nil {
		return WriteError(c, err)
	}
	return c.JSON(project)
}

func (h *ProjectHandler) CreateProject(c fiber.Ctx) error {
	var req appproj.CreateProjectRequest
	if err := c.Bind().Body(&req); err != nil {
		return WriteError(c, err)
	}
	project, err := h.usecase.CreateProject(req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(project)
}

func (h *ProjectHandler) UpdateProject(c fiber.Ctx) error {
	var req appproj.UpdateProjectRequest
	if err := c.Bind().Body(&req); err != nil {
		return WriteError(c, err)
	}
	project, err := h.usecase.UpdateProject(c.Params("project_iid"), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.JSON(project)
}

func (h *ProjectHandler) DeleteProject(c fiber.Ctx) error {
	err := h.usecase.DeleteProject(c.Params("project_iid"))
	if err != nil {
		return WriteError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *ProjectHandler) ListServices(c fiber.Ctx) error {
	services, err := h.usecase.ListServices(c.Params("project_iid"))
	if err != nil {
		return WriteError(c, err)
	}
	return c.JSON(services)
}

func (h *ProjectHandler) GetService(c fiber.Ctx) error {
	service, err := h.usecase.GetService(c.Params("project_iid"), c.Params("service_iid"))
	if err != nil {
		return WriteError(c, err)
	}
	return c.JSON(service)
}

func (h *ProjectHandler) CreateService(c fiber.Ctx) error {
	var req appproj.CreateServiceRequest
	if err := c.Bind().Body(&req); err != nil {
		return WriteError(c, err)
	}
	service, err := h.usecase.CreateService(c.Params("project_iid"), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(service)
}

func (h *ProjectHandler) UpdateService(c fiber.Ctx) error {
	var req appproj.UpdateServiceRequest
	if err := c.Bind().Body(&req); err != nil {
		return WriteError(c, err)
	}
	service, err := h.usecase.UpdateService(c.Params("project_iid"), c.Params("service_iid"), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.JSON(service)
}

func (h *ProjectHandler) DeleteService(c fiber.Ctx) error {
	err := h.usecase.DeleteService(c.Params("project_iid"), c.Params("service_iid"))
	if err != nil {
		return WriteError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
