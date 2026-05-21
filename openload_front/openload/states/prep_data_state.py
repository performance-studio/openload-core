"""State for the prepare-data feature."""

from __future__ import annotations

import logging

import reflex as rx

from ..core.api import PrepareDataAPIClient
from ..shared.models.prepare_data import DatasetModel
from ..shared.utils import parse_query_params
from .prep_data_wizard_state import PrepareDataWizardState

logger = logging.getLogger(__name__)


class PrepareDataState(PrepareDataWizardState):
    """Feature state for prepare-data (dataset creation and management)."""

    # List page
    datasets: list[DatasetModel] = []
    is_loading: bool = False
    error_message: str = ""
    search_query: str = ""
    filter_status: str = "all"
    filter_scope: str = "all"

    # Detail page
    current_dataset: DatasetModel = DatasetModel()
    current_rows: list[dict] = []
    rows_page: int = 1
    rows_page_size: int = 10
    rows_total: int = 0
    is_executing: bool = False
    is_loading_rows: bool = False
    show_delete_confirm: bool = False

    # ------------------------------------------------------------------ list page

    def on_mount_list(self) -> None:
        self.error_message = ""
        self.load_datasets()

    def set_search_query(self, value: str) -> None:
        self.search_query = value

    def set_filter_status(self, value: str) -> None:
        self.filter_status = value

    def set_filter_scope(self, value: str) -> None:
        self.filter_scope = value

    def load_datasets(self) -> None:
        self.is_loading = True
        self.error_message = ""

        filters = {}
        if self.search_query:
            filters["search"] = self.search_query
        if self.filter_status != "all":
            filters["status"] = self.filter_status
        if self.filter_scope != "all":
            filters["scope"] = self.filter_scope

        try:
            data = PrepareDataAPIClient.list_datasets(**filters)
            self.datasets = [DatasetModel(**item.model_dump()) for item in data]
        except Exception as e:
            logger.error(f"Error loading datasets: {e}")
            self.error_message = str(e)
            self.datasets = []
        finally:
            self.is_loading = False

    def delete_dataset(self, dataset_id: str):
        self.show_delete_confirm = False
        try:
            result = PrepareDataAPIClient.delete_dataset(dataset_id)
            if result.ok:
                self.datasets = [d for d in self.datasets if d.dataset_id != dataset_id]
                self.current_dataset = DatasetModel()
                yield rx.redirect("/prepare-data")
                yield rx.toast.success("Dataset deleted.")
            else:
                self.error_message = result.error or "Failed to delete dataset."
        except Exception as e:
            logger.error(f"Error deleting dataset: {e}")
            self.error_message = "Failed to delete dataset."

    def open_delete_confirm(self) -> None:
        self.show_delete_confirm = True

    def close_delete_confirm(self) -> None:
        self.show_delete_confirm = False

    def clone_dataset(self, dataset_id: str):
        try:
            result = PrepareDataAPIClient.clone_dataset(dataset_id)
            if result.ok:
                self.error_message = ""
                self.load_datasets()
                yield rx.toast.success("Dataset cloned successfully.")
            else:
                self.error_message = result.error or "Failed to clone dataset."
        except Exception as e:
            logger.error(f"Error cloning dataset: {e}")
            self.error_message = "Failed to clone dataset."

    # ------------------------------------------------------------------ detail page

    def on_mount_detail(self):
        self.error_message = ""
        self.current_dataset = DatasetModel()
        self.current_rows = []
        self.rows_page = 1
        self.rows_total = 0
        dataset_id = self._get_dataset_id_from_params()
        if not dataset_id:
            yield rx.redirect("/prepare-data")
            return
        self.load_dataset_detail(dataset_id)

    def _get_dataset_id_from_params(self) -> str:
        try:
            if not self.router:
                return ""
            url = self.router.url
            if not url:
                return ""
            params = parse_query_params(url)
            return params.get("dataset_id", "")
        except Exception as e:
            logger.error(f"Error parsing dataset_id from params: {e}")
            return ""

    def load_dataset_detail(self, dataset_id: str) -> None:
        self.is_loading = True
        try:
            data = PrepareDataAPIClient.get_dataset(dataset_id)
            if data:
                self.current_dataset = data
                self.load_rows()
            else:
                self.error_message = "Dataset not found"
        except Exception as e:
            logger.error(f"Error loading dataset: {e}")
            self.current_dataset = DatasetModel()
            self.error_message = "Failed to load dataset."
        finally:
            self.is_loading = False

    def execute_dataset(self) -> None:
        if not self.current_dataset.dataset_id:
            self.error_message = "No dataset loaded"
            return
        self.is_executing = True
        try:
            result = PrepareDataAPIClient.execute_dataset(self.current_dataset.dataset_id)
            if result.ok:
                self.current_dataset = DatasetModel.model_validate(result.data or {})
                if self.current_dataset.status == "completed":
                    self.load_rows()
            else:
                self.error_message = result.error or "Failed to execute dataset"
        except Exception as e:
            logger.error(f"Error executing dataset: {e}")
            self.error_message = "Failed to execute dataset."
        finally:
            self.is_executing = False

    def regenerate_dataset(self) -> None:
        self.is_executing = True
        try:
            result = PrepareDataAPIClient.regenerate_dataset(self.current_dataset.dataset_id)
            if result.ok:
                self.current_dataset = DatasetModel.model_validate(result.data or {})
                if self.current_dataset.status == "completed":
                    self.load_rows()
            else:
                self.error_message = result.error or "Failed to regenerate dataset"
        except Exception as e:
            logger.error(f"Error regenerating dataset: {e}")
            self.error_message = "Failed to regenerate dataset."
        finally:
            self.is_executing = False

    def run_dataset(self) -> None:
        """Run or re-run: calls execute for drafts, regenerate (version++) for completed/failed."""
        self.is_executing = True
        self.error_message = ""
        try:
            if self.current_dataset.status == "draft":
                result = PrepareDataAPIClient.execute_dataset(self.current_dataset.dataset_id)
            else:
                result = PrepareDataAPIClient.regenerate_dataset(self.current_dataset.dataset_id)
            if result.ok:
                self.current_dataset = DatasetModel.model_validate(result.data or {})
                if self.current_dataset.status == "completed":
                    self.load_rows()
            else:
                self.error_message = result.error or "Failed to run dataset"
        except Exception as e:
            logger.error(f"Error running dataset: {e}")
            self.error_message = "Failed to run dataset."
        finally:
            self.is_executing = False

    def go_to_clone(self):
        """Redirect to the create wizard pre-filled with a copy of the current dataset."""
        yield rx.redirect(f"/prepare-data/create?clone={self.current_dataset.dataset_id}")

    def go_to_edit(self):
        """Redirect to the create wizard pre-filled for editing the current dataset."""
        yield rx.redirect(f"/prepare-data/create?edit={self.current_dataset.dataset_id}")

    def load_rows(self) -> None:
        self.is_loading_rows = True
        try:
            result = PrepareDataAPIClient.get_rows(self.current_dataset.dataset_id, self.rows_page, self.rows_page_size)
            if result:
                columns = self.current_dataset.columns
                self.current_rows = [{col: row.get(col, "") for col in columns} for row in result.rows]
                self.rows_total = result.total
        except Exception as e:
            logger.error(f"Error loading rows: {e}")
        finally:
            self.is_loading_rows = False

    def export_rows_csv(self):
        import csv
        import io

        if not self.current_rows or not self.current_dataset.columns:
            yield rx.toast.error("No rows to export.")
            return
        output = io.StringIO()
        writer = csv.DictWriter(output, fieldnames=self.current_dataset.columns, extrasaction="ignore")
        writer.writeheader()
        writer.writerows(self.current_rows)
        filename = (self.current_dataset.name or "dataset") + ".csv"
        yield rx.download(data=output.getvalue().encode(), filename=filename)

    def set_rows_page(self, page: int) -> None:
        self.rows_page = page
        self.load_rows()

    def next_rows_page(self) -> None:
        if self.rows_page < self.rows_total_pages:
            self.set_rows_page(self.rows_page + 1)

    def prev_rows_page(self) -> None:
        if self.rows_page > 1:
            self.set_rows_page(self.rows_page - 1)

    # ------------------------------------------------------------------ computed vars

    @rx.var
    def has_any_datasets(self) -> bool:
        return len(self.datasets) > 0

    @rx.var
    def is_filtered(self) -> bool:
        return bool(self.search_query) or self.filter_status != "all" or self.filter_scope != "all"

    @rx.var
    def filtered_datasets(self) -> list[DatasetModel]:
        result = self.datasets
        if self.search_query:
            q = self.search_query.lower()
            result = [d for d in result if q in d.name.lower() or q in d.description.lower()]
        if self.filter_status != "all":
            result = [d for d in result if d.status == self.filter_status]
        if self.filter_scope != "all":
            result = [d for d in result if d.scope == self.filter_scope]
        return result

    @rx.var
    def rows_total_pages(self) -> int:
        if self.rows_page_size <= 0:
            return 1
        return max(1, (self.rows_total + self.rows_page_size - 1) // self.rows_page_size)

    @rx.var
    def rows_page_start(self) -> int:
        if self.rows_total == 0:
            return 0
        return (self.rows_page - 1) * self.rows_page_size + 1

    @rx.var
    def rows_page_end(self) -> int:
        return min(self.rows_page * self.rows_page_size, self.rows_total)

    @rx.var
    def wizard_run_label(self) -> str:
        return "Run" if self.current_dataset.status == "draft" else "Re-run"
