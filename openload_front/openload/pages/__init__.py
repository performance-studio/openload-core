from .analytics import analytics
from .analytics_run import run_analytics
from .app_info import app_info
from .compare import compare
from .create_project import create_project
from .create_service import create_service
from .create_test import create_test
from .index import index
from .not_found_page import not_found
from .prepare_data import create_dataset_page, prepare_data_detail_page, prepare_data_page
from .project_detail import project_detail
from .projects import projects
from .scheduled_runs import edit_scheduled_run, scheduled_run_detail, scheduled_runs
from .service_detail import service_detail

__all__ = [
    "analytics",
    "app_info",
    "compare",
    "create_dataset_page",
    "create_project",
    "create_service",
    "create_test",
    "edit_scheduled_run",
    "index",
    "not_found",
    "prepare_data_detail_page",
    "prepare_data_page",
    "project_detail",
    "projects",
    "run_analytics",
    "scheduled_run_detail",
    "scheduled_runs",
    "service_detail",
]
