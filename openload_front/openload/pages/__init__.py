from .index import index
from .projects import projects
from .create_project import create_project
from .project_detail import project_detail
from .create_service import create_service
from .service_detail import service_detail
from .create_test import create_test
from .not_found_page import not_found
from .analytics import analytics
from .analytics_run import run_analytics  # imports from package/module
from .scheduled_runs import scheduled_runs, scheduled_run_detail, edit_scheduled_run
from .compare import compare
from .sequences import sequences_list, sequences_detail


__all__ = [
    "index",
    "projects",
    "create_project",
    "project_detail",
    "create_service",
    "service_detail",
    "create_test",
    "not_found",
    "analytics",
    "run_analytics",
    "scheduled_runs",
    "scheduled_run_detail",
    "edit_scheduled_run",
    "compare",
    "sequences_list",
    "sequences_detail",
]
