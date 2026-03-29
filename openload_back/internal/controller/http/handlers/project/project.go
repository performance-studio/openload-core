package project

import (
	"openload-backend/internal/controller/http/helpers"
	"openload-backend/internal/entity"
	"openload-backend/internal/usecase"

	"github.com/gofiber/fiber/v3"
)

type Handler struct {
	projects *usecase.ProjectUsecase
}

func New(projectsUsecase *usecase.ProjectUsecase) *Handler {
	return &Handler{projects: projectsUsecase}
}

func (h *Handler) ListProjects(c fiber.Ctx) error {
	projects, err := h.projects.ListProjects()
	if err != nil {
		return helpers.WriteError(c, err)
	}
	return c.JSON(projects)
}

func (h *Handler) GetProject(c fiber.Ctx) error {
	project, err := h.projects.GetProject(c.Params("project_iid"))
	if err != nil {
		return helpers.WriteError(c, err)
	}
	return c.JSON(project)
}

func (h *Handler) CreateProject(c fiber.Ctx) error {
	var req entity.CreateProjectRequest
	if err := c.Bind().Body(&req); err != nil {
		return helpers.WriteError(c, entity.ValidationError{Detail: "invalid request body"})
	}
	project, err := h.projects.CreateProject(req)
	if err != nil {
		return helpers.WriteError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(project)
}

func (h *Handler) UpdateProject(c fiber.Ctx) error {
	var req entity.UpdateProjectRequest
	if err := c.Bind().Body(&req); err != nil {
		return helpers.WriteError(c, entity.ValidationError{Detail: "invalid request body"})
	}
	project, err := h.projects.UpdateProject(c.Params("project_iid"), req)
	if err != nil {
		return helpers.WriteError(c, err)
	}
	return c.JSON(project)
}

func (h *Handler) DeleteProject(c fiber.Ctx) error {
	err := h.projects.DeleteProject(c.Params("project_iid"))
	if err != nil {
		return helpers.WriteError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *Handler) ListServices(c fiber.Ctx) error {
	services, err := h.projects.ListServices(c.Params("project_iid"))
	if err != nil {
		return helpers.WriteError(c, err)
	}
	return c.JSON(services)
}

func (h *Handler) GetService(c fiber.Ctx) error {
	service, err := h.projects.GetService(c.Params("project_iid"), c.Params("service_iid"))
	if err != nil {
		return helpers.WriteError(c, err)
	}
	return c.JSON(service)
}

func (h *Handler) CreateService(c fiber.Ctx) error {
	var req entity.CreateServiceRequest
	if err := c.Bind().Body(&req); err != nil {
		return helpers.WriteError(c, entity.ValidationError{Detail: "invalid request body"})
	}
	service, err := h.projects.CreateService(c.Params("project_iid"), req)
	if err != nil {
		return helpers.WriteError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(service)
}

func (h *Handler) UpdateService(c fiber.Ctx) error {
	var req entity.UpdateServiceRequest
	if err := c.Bind().Body(&req); err != nil {
		return helpers.WriteError(c, entity.ValidationError{Detail: "invalid request body"})
	}
	service, err := h.projects.UpdateService(c.Params("project_iid"), c.Params("service_iid"), req)
	if err != nil {
		return helpers.WriteError(c, err)
	}
	return c.JSON(service)
}

func (h *Handler) DeleteService(c fiber.Ctx) error {
	err := h.projects.DeleteService(c.Params("project_iid"), c.Params("service_iid"))
	if err != nil {
		return helpers.WriteError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
