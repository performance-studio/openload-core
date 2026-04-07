package handlers

import (
	"strconv"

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
	pageStr := c.Query("page")
	if pageStr == "" {
		// No pagination params: return full list (used by dropdowns/cache)
		projects, err := h.usecase.ListProjects()
		if err != nil {
			return WriteError(c, err)
		}
		return c.JSON(projects)
	}

	page, _ := strconv.Atoi(pageStr)
	pageSize, _ := strconv.Atoi(c.Query("page_size", "20"))
	projects, total, err := h.usecase.ListProjectsPaginated(page, pageSize)
	if err != nil {
		return WriteError(c, err)
	}
	return c.JSON(fiber.Map{
		"projects":  projects,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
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
	projectIID := c.Params("project_iid")
	pageStr := c.Query("page")
	if pageStr == "" {
		services, err := h.usecase.ListServices(projectIID)
		if err != nil {
			return WriteError(c, err)
		}
		return c.JSON(services)
	}

	page, _ := strconv.Atoi(pageStr)
	pageSize, _ := strconv.Atoi(c.Query("page_size", "20"))
	services, total, err := h.usecase.ListServicesPaginated(projectIID, page, pageSize)
	if err != nil {
		return WriteError(c, err)
	}
	return c.JSON(fiber.Map{
		"services":  services,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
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
