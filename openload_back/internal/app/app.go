package app

import (
	"openload-backend/config"
	analyticshandler "openload-backend/internal/controller/http/handlers/analytics"
	projecthandler "openload-backend/internal/controller/http/handlers/project"
	"openload-backend/internal/usecase"

	"gorm.io/gorm"
)

type Application struct {
	Config           config.Config
	DB               *gorm.DB
	AnalyticsUsecase *usecase.AnalyticsUsecase
	AnalyticsHandler *analyticshandler.Handler
	ProjectUsecase   *usecase.ProjectUsecase
	ProjectHandler   *projecthandler.Handler
}
