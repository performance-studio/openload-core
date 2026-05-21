"""Wizard state for the prepare-data dataset creation flow."""

from __future__ import annotations

import contextlib
import logging

from copy import deepcopy

import reflex as rx

from ..core.api import PrepareDataAPIClient
from ..shared.models.prepare_data import BodyParamModel, DatasetModel, ExtractorModel, RouteModel
from ..shared.utils import parse_query_params
from ..shared.utils.validation import parse_positive_int

logger = logging.getLogger(__name__)


class PrepareDataWizardState(rx.State):
    """Wizard vars and methods for dataset creation and editing."""

    # Wizard
    wizard_step: int = 1
    wizard_name: str = ""
    wizard_description: str = ""
    wizard_active_phase: str = "main"
    wizard_main_routes: list[RouteModel] = []
    wizard_pre_routes: list[RouteModel] = []
    wizard_post_routes: list[RouteModel] = []
    wizard_extractors: list[ExtractorModel] = []
    wizard_collect_mode: str = "repeat"
    wizard_repeat_count: int = 10
    wizard_batch_array_path: str = ""
    wizard_scope: str = "global"
    wizard_visibility: str = "owner"
    wizard_retention_days: int = 0
    wizard_project_iid: str = ""
    wizard_service_iid: str = ""
    wizard_preview_rows: list[dict] = []
    wizard_preview_error: str = ""
    wizard_preview_loading: bool = False
    wizard_save_loading: bool = False
    wizard_error: str = ""
    wizard_saved_dataset_id: str = ""
    wizard_edit_mode: bool = False

    # Import dialog
    import_dialog_for_route: int = -1
    import_route_index: int = 0
    import_active_phase: str = "main"
    import_collection: str = "query_params"
    import_key: str = ""
    import_strategy: str = "round-robin"
    import_mode: str = "single"
    import_text: str = ""

    def wizard_cancel(self):
        """Cancel the wizard: go back to detail page (edit mode) or list page (create mode)."""
        if self.wizard_edit_mode and self.wizard_saved_dataset_id:
            yield rx.redirect(f"/prepare-data/detail?dataset_id={self.wizard_saved_dataset_id}")
        else:
            yield rx.redirect("/prepare-data")

    # ------------------------------------------------------------------ wizard navigation

    def wizard_next(self):
        if self.wizard_step == 2:
            for i, route in enumerate(self.wizard_main_routes):
                tms = route.timeout_ms or "0"
                err = parse_positive_int(tms, f"Route {i + 1}: Request Timeout", 0)
                if err:
                    yield rx.toast.error(err, duration=4000)
                    return
        if self.wizard_can_advance:
            self.wizard_step += 1
            self.wizard_error = ""
            return
        yield rx.toast.error(self._wizard_validation_message(), duration=4000)

    def _wizard_validation_message(self) -> str:
        if self.wizard_step == 1:
            return "Dataset Name is required."
        if self.wizard_step == 2:
            return "Add at least one main route before continuing."
        if self.wizard_step == 3:
            return "Add at least one extractor before continuing."
        if self.wizard_step == 4:
            if self.wizard_collect_mode == "repeat":
                return "Repeat Count must be a number between 1 and 1000."
            return "Array Path is required (e.g. $.users)."
        return "Please fill all required fields before continuing."

    def wizard_prev(self) -> None:
        if self.wizard_step > 1:
            self.wizard_step -= 1
            self.wizard_error = ""

    def _wizard_clear_state(self) -> None:
        """Reset all wizard vars without any side-effects (no API calls)."""
        self.wizard_step = 1
        self.wizard_name = ""
        self.wizard_description = ""
        self.wizard_active_phase = "main"
        self.wizard_main_routes = []
        self.wizard_pre_routes = []
        self.wizard_post_routes = []
        self.wizard_extractors = []
        self.wizard_collect_mode = "repeat"
        self.wizard_repeat_count = 10
        self.wizard_batch_array_path = ""
        self.wizard_scope = "global"
        self.wizard_visibility = "owner"
        self.wizard_retention_days = 0
        self.wizard_project_iid = ""
        self.wizard_service_iid = ""
        self.wizard_preview_rows = []
        self.wizard_preview_error = ""
        self.wizard_preview_loading = False
        self.wizard_save_loading = False
        self.wizard_saved_dataset_id = ""
        self.wizard_error = ""
        self.wizard_edit_mode = False

    def wizard_reset(self) -> None:
        """Full reset: delete orphaned draft (create flow only), then clear state."""
        if self.wizard_saved_dataset_id and not self.wizard_edit_mode:
            with contextlib.suppress(Exception):
                PrepareDataAPIClient.delete_dataset(self.wizard_saved_dataset_id)
        self._wizard_clear_state()

    def wizard_init(self) -> None:
        """on_load handler for the create page — resets, or pre-fills for edit/clone."""
        try:
            url = str(self.router.url) if self.router else ""
            params = parse_query_params(url)
            edit_id = params.get("edit", "")
            clone_id = params.get("clone", "")
        except Exception:
            edit_id = ""
            clone_id = ""

        if edit_id or clone_id:
            self._wizard_clear_state()
            dataset_id = edit_id or clone_id
            try:
                data = PrepareDataAPIClient.get_dataset(dataset_id)
                if data:
                    self._prefill_from_dataset(data, is_clone=bool(clone_id))
                    if edit_id:
                        self.wizard_saved_dataset_id = edit_id
                        self.wizard_edit_mode = True
            except Exception as e:
                logger.error(f"Error loading dataset for wizard: {e}")
        else:
            self.wizard_reset()

    def _prefill_from_dataset(self, data: DatasetModel, is_clone: bool = False) -> None:
        """Populate wizard fields from a DatasetModel (full detail response)."""
        self.wizard_name = data.name + (" (copy)" if is_clone else "")
        self.wizard_description = data.description
        self.wizard_main_routes = [RouteModel.model_validate(r) for r in data.routes]
        self.wizard_pre_routes = [RouteModel.model_validate(r) for r in data.pre_routes]
        self.wizard_post_routes = [RouteModel.model_validate(r) for r in data.post_routes]
        self.wizard_extractors = [ExtractorModel.model_validate(e) for e in data.extractors]
        self.wizard_collect_mode = data.collect_mode
        self.wizard_repeat_count = data.repeat_count
        self.wizard_batch_array_path = data.batch_array_path
        self.wizard_scope = data.scope
        self.wizard_visibility = data.visibility
        self.wizard_retention_days = data.retention_days
        self.wizard_project_iid = data.project_iid
        self.wizard_service_iid = data.service_iid

    # ------------------------------------------------------------------ wizard step 1

    def set_wizard_name(self, v: str) -> None:
        self.wizard_name = v

    def set_wizard_description(self, v: str) -> None:
        self.wizard_description = v

    # ------------------------------------------------------------------ wizard step 2 (routes)

    def set_wizard_active_phase(self, phase: str) -> None:
        self.wizard_active_phase = phase

    def _get_active_routes(self) -> list[RouteModel]:
        if self.wizard_active_phase == "pre":
            return deepcopy(self.wizard_pre_routes)
        if self.wizard_active_phase == "post":
            return deepcopy(self.wizard_post_routes)
        return deepcopy(self.wizard_main_routes)

    def _set_active_routes(self, routes: list[RouteModel]) -> None:
        if self.wizard_active_phase == "pre":
            self.wizard_pre_routes = routes
        elif self.wizard_active_phase == "post":
            self.wizard_post_routes = routes
        else:
            self.wizard_main_routes = routes

    def add_route(self) -> None:
        routes = self._get_active_routes()
        routes.append(RouteModel())
        self._set_active_routes(routes)

    def remove_route(self, index: int) -> None:
        routes = self._get_active_routes()
        if 0 <= index < len(routes):
            routes.pop(index)
        self._set_active_routes(routes)

    def update_route_field(self, index: int, field: str, value: str) -> None:
        routes = self._get_active_routes()
        if 0 <= index < len(routes):
            route_dict = routes[index].model_dump()
            route_dict[field] = value
            routes[index] = RouteModel(**route_dict)
        self._set_active_routes(routes)

    def add_route_item(self, route_index: int, collection: str) -> None:
        routes = self._get_active_routes()
        if 0 <= route_index < len(routes) and collection in ("headers", "query_params", "path_params"):
            route_dict = routes[route_index].model_dump()
            route_dict[collection].append({"key": "", "value": ""})
            routes[route_index] = RouteModel(**route_dict)
        self._set_active_routes(routes)

    def remove_route_item(self, route_index: int, collection: str, item_index: int) -> None:
        routes = self._get_active_routes()
        if (
            0 <= route_index < len(routes)
            and collection in ("headers", "query_params", "path_params")
            and 0 <= item_index < len(routes[route_index].model_dump()[collection])
        ):
            route_dict = routes[route_index].model_dump()
            route_dict[collection].pop(item_index)
            routes[route_index] = RouteModel(**route_dict)
        self._set_active_routes(routes)

    def update_route_item(self, route_index: int, collection: str, item_index: int, field: str, value: str) -> None:
        routes = self._get_active_routes()
        if (
            0 <= route_index < len(routes)
            and collection in ("headers", "query_params", "path_params")
            and 0 <= item_index < len(routes[route_index].model_dump()[collection])
        ):
            route_dict = routes[route_index].model_dump()
            route_dict[collection][item_index][field] = value
            routes[route_index] = RouteModel(**route_dict)
        self._set_active_routes(routes)

    def remove_body_param(self, route_index: int, param_index: int) -> None:
        routes = self._get_active_routes()
        if 0 <= route_index < len(routes):
            params = deepcopy(routes[route_index].body_params)
            if 0 <= param_index < len(params):
                params.pop(param_index)
                route_dict = routes[route_index].model_dump()
                route_dict["body_params"] = [p.model_dump() for p in params]
                routes[route_index] = RouteModel(**route_dict)
        self._set_active_routes(routes)

    def set_route_body_content_type(self, route_index: int, value: str) -> None:
        routes = self._get_active_routes()
        if 0 <= route_index < len(routes):
            route_dict = routes[route_index].model_dump()
            route_dict["body_payload"]["content_type"] = value
            routes[route_index] = RouteModel(**route_dict)
        self._set_active_routes(routes)

    def set_route_body_text(self, route_index: int, value: str) -> None:
        routes = self._get_active_routes()
        if 0 <= route_index < len(routes):
            route_dict = routes[route_index].model_dump()
            route_dict["body_payload"]["text_body"] = value
            routes[route_index] = RouteModel(**route_dict)
        self._set_active_routes(routes)

    # ------------------------------------------------------------------ import dialog

    def open_import_dialog(self, route_index: int, collection: str) -> None:
        self.import_active_phase = self.wizard_active_phase
        self.import_dialog_for_route = route_index
        self.import_route_index = route_index
        self.import_collection = collection
        self.import_key = ""
        self.import_strategy = "round-robin"
        self.import_mode = "single"
        self.import_text = ""

    def close_import_dialog(self) -> None:
        self.import_dialog_for_route = -1
        self.import_text = ""

    def set_import_key(self, value: str) -> None:
        self.import_key = value

    def set_import_strategy(self, value: str) -> None:
        self.import_strategy = value

    def set_import_text(self, value: str) -> None:
        self.import_text = value

    def set_import_collection(self, collection: str) -> None:
        self.import_collection = collection

    def set_import_mode(self, mode: str) -> None:
        self.import_mode = mode

    def submit_import_items(self) -> None:
        if not self.import_text.strip():
            return
        valid_collections = ("query_params", "headers", "path_params", "body_params")
        if self.import_collection not in valid_collections or self.import_route_index < 0:
            return

        if self.import_active_phase == "pre":
            routes = deepcopy(self.wizard_pre_routes)
        elif self.import_active_phase == "post":
            routes = deepcopy(self.wizard_post_routes)
        else:
            routes = deepcopy(self.wizard_main_routes)

        if self.import_route_index >= len(routes):
            return

        route_dict = routes[self.import_route_index].model_dump()

        if self.import_collection == "body_params":
            body_params = deepcopy(routes[self.import_route_index].body_params)
            if self.import_mode == "multi":
                for line in self.import_text.splitlines():
                    line = line.strip()
                    if not line or "=" not in line:
                        continue
                    name, _, vals = line.partition("=")
                    name = name.strip()
                    if not name:
                        continue
                    param = BodyParamModel(name=name, values_str=vals.strip())
                    existing = next((i for i, p in enumerate(body_params) if p.name == name), None)
                    if existing is not None:
                        body_params[existing] = param
                    else:
                        body_params.append(param)
            else:
                if not self.import_key.strip():
                    return
                lines = [ln.strip() for ln in self.import_text.splitlines() if ln.strip()]
                if not lines:
                    return
                name = self.import_key.strip()
                param = BodyParamModel(name=name, values_str=", ".join(lines))
                existing = next((i for i, p in enumerate(body_params) if p.name == name), None)
                if existing is not None:
                    body_params[existing] = param
                else:
                    body_params.append(param)
            route_dict["body_params"] = [p.model_dump() for p in body_params]
        else:
            items = route_dict[self.import_collection]
            if self.import_mode == "multi":
                for line in self.import_text.splitlines():
                    line = line.strip()
                    if not line or "=" not in line:
                        continue
                    key, _, val = line.partition("=")
                    key, val = key.strip(), val.strip()
                    if not key:
                        continue
                    new_item = {"key": key, "value": val}
                    existing = next((i for i, it in enumerate(items) if it.get("key") == key), None)
                    if existing is not None:
                        items[existing] = new_item
                    else:
                        items.append(new_item)
            else:
                if not self.import_key.strip():
                    return
                lines = [ln.strip() for ln in self.import_text.splitlines() if ln.strip()]
                if not lines:
                    return
                new_item = {"key": self.import_key.strip(), "value": lines[0]}
                existing = next((i for i, it in enumerate(items) if it.get("key") == self.import_key.strip()), None)
                if existing is not None:
                    items[existing] = new_item
                else:
                    items.append(new_item)
            route_dict[self.import_collection] = items

        routes[self.import_route_index] = RouteModel(**route_dict)

        if self.import_active_phase == "pre":
            self.wizard_pre_routes = routes
        elif self.import_active_phase == "post":
            self.wizard_post_routes = routes
        else:
            self.wizard_main_routes = routes

        self.close_import_dialog()

    # ------------------------------------------------------------------ wizard step 3 (extractors)

    def add_extractor(self) -> None:
        extractors = deepcopy(self.wizard_extractors)
        extractors.append(ExtractorModel())
        self.wizard_extractors = extractors

    def remove_extractor(self, index: int) -> None:
        extractors = deepcopy(self.wizard_extractors)
        if 0 <= index < len(extractors):
            extractors.pop(index)
        self.wizard_extractors = extractors

    def update_extractor_field(self, index: int, field: str, value: str) -> None:
        extractors = deepcopy(self.wizard_extractors)
        if 0 <= index < len(extractors):
            ext_dict = extractors[index].model_dump()
            ext_dict[field] = value
            extractors[index] = ExtractorModel(**ext_dict)
        self.wizard_extractors = extractors

    # ------------------------------------------------------------------ wizard step 4 (config)

    def set_wizard_collect_mode(self, v: str) -> None:
        self.wizard_collect_mode = v

    def set_wizard_repeat_count(self, v: str) -> None:
        try:
            self.wizard_repeat_count = int(v) if v else 0
        except ValueError:
            self.wizard_repeat_count = 0

    def set_wizard_batch_array_path(self, v: str) -> None:
        self.wizard_batch_array_path = v

    def set_wizard_scope(self, v: str) -> None:
        self.wizard_scope = v

    def set_wizard_visibility(self, v: str) -> None:
        self.wizard_visibility = v

    def set_wizard_retention_days(self, v: str) -> None:
        try:
            self.wizard_retention_days = max(0, int(v)) if v else 0
        except ValueError:
            self.wizard_retention_days = 0

    def set_wizard_project_iid(self, v: str) -> None:
        self.wizard_project_iid = v

    def set_wizard_service_iid(self, v: str) -> None:
        self.wizard_service_iid = v

    # ------------------------------------------------------------------ wizard step 5 (preview)

    def generate_preview(self) -> None:
        self.wizard_preview_loading = True
        self.wizard_preview_error = ""
        self.wizard_preview_rows = []

        try:
            payload = self._build_wizard_payload()

            if self.wizard_saved_dataset_id:
                result = PrepareDataAPIClient.update_dataset(self.wizard_saved_dataset_id, payload)
            else:
                result = PrepareDataAPIClient.create_dataset(payload)

            if not result.ok:
                self.wizard_preview_error = result.error or "Failed to save draft"
                return

            dataset_id = (result.data or {}).get("dataset_id", "")
            if not dataset_id:
                self.wizard_preview_error = "No dataset ID returned"
                return

            self.wizard_saved_dataset_id = dataset_id

            preview_result = PrepareDataAPIClient.preview_dataset(dataset_id)
            if preview_result:
                self.wizard_preview_rows = preview_result.rows
                if preview_result.error:
                    self.wizard_preview_error = preview_result.error
        except Exception as e:
            logger.error(f"Error generating preview: {e}")
            self.wizard_preview_error = "Preview failed. Check your route configuration and try again."
        finally:
            self.wizard_preview_loading = False

    # ------------------------------------------------------------------ wizard step 6 (confirm)

    def save_and_execute(self) -> None:
        self.wizard_save_loading = True
        self.wizard_error = ""

        try:
            payload = self._build_wizard_payload()

            if self.wizard_saved_dataset_id:
                result = PrepareDataAPIClient.update_dataset(self.wizard_saved_dataset_id, payload)
            else:
                result = PrepareDataAPIClient.create_dataset(payload)

            if not result.ok:
                self.wizard_error = result.error or "Failed to save dataset"
                return

            dataset_id = (result.data or {}).get("dataset_id", "")
            self.wizard_saved_dataset_id = dataset_id

            if self.wizard_edit_mode:
                # Edit mode: save config only, let the user decide when to re-run
                self._wizard_clear_state()
                yield rx.redirect(f"/prepare-data/detail?dataset_id={dataset_id}")
                return

            exec_result = PrepareDataAPIClient.execute_dataset(dataset_id)
            if not exec_result.ok:
                self.wizard_error = exec_result.error or "Failed to execute dataset"
                return

            # Clear state before redirect so wizard_reset won't treat this as an
            # orphaned draft the next time the user opens the create wizard.
            self._wizard_clear_state()
            yield rx.redirect(f"/prepare-data/detail?dataset_id={dataset_id}")
        except Exception as e:
            logger.error(f"Error saving and executing: {e}")
            self.wizard_error = "An unexpected error occurred. Please try again."
        finally:
            self.wizard_save_loading = False

    def _build_wizard_payload(self) -> dict:
        return {
            "name": self.wizard_name,
            "description": self.wizard_description,
            "routes": [r.model_dump() for r in self.wizard_main_routes],
            "pre_routes": [r.model_dump() for r in self.wizard_pre_routes],
            "post_routes": [r.model_dump() for r in self.wizard_post_routes],
            "extractors": [
                {
                    "column": e.column,
                    "extractor_type": e.extractor_type,
                    "path": e.path,
                }
                for e in self.wizard_extractors
            ],
            "collect_mode": self.wizard_collect_mode,
            "repeat_count": self.wizard_repeat_count,
            "batch_array_path": self.wizard_batch_array_path,
            "scope": self.wizard_scope,
            "visibility": self.wizard_visibility,
            "retention_days": self.wizard_retention_days,
            "project_iid": self.wizard_project_iid,
            "service_iid": self.wizard_service_iid,
        }

    # ------------------------------------------------------------------ computed vars

    @rx.var
    def wizard_active_routes(self) -> list[RouteModel]:
        if self.wizard_active_phase == "pre":
            return self.wizard_pre_routes
        if self.wizard_active_phase == "post":
            return self.wizard_post_routes
        return self.wizard_main_routes

    @rx.var
    def wizard_can_advance(self) -> bool:
        if self.wizard_step == 1:
            return bool(self.wizard_name)
        if self.wizard_step == 2:
            if not self.wizard_main_routes:
                return False
            for route in self.wizard_main_routes:
                try:
                    if int(route.timeout_ms or "0") < 0:
                        return False
                except (ValueError, TypeError):
                    return False
            return True
        if self.wizard_step == 3:
            return len(self.wizard_extractors) > 0
        if self.wizard_step == 4:
            if self.wizard_collect_mode == "repeat":
                return 1 <= self.wizard_repeat_count <= 1000
            return bool(self.wizard_batch_array_path)
        return True
