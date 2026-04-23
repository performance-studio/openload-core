"""Project API calls (extracted from service layer)."""

from ...core.services.project_service import (
    create_project as _create_project,
)
from ...core.services.project_service import (
    create_service as _create_service,
)
from ...core.services.project_service import (
    delete_project as _delete_project,
)
from ...core.services.project_service import (
    delete_service as _delete_service,
)
from ...core.services.project_service import (
    get_project as _get_project,
)
from ...core.services.project_service import (
    get_projects as _get_projects,
)
from ...core.services.project_service import (
    get_service as _get_service,
)
from ...core.services.project_service import (
    get_services as _get_services,
)
from ...core.services.project_service import (
    update_project as _update_project,
)
from ...core.services.project_service import (
    update_service as _update_service,
)

# Re-export with same names for feature encapsulation
list_projects = _get_projects
get_project_by_iid = _get_project
list_services = _get_services
get_service_by_iid = _get_service
create_new_project = _create_project
create_new_service = _create_service
update_existing_project = _update_project
delete_project_by_iid = _delete_project
update_existing_service = _update_service
delete_service_by_iid = _delete_service
