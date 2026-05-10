"""Dataset selection state for load test creation."""

import logging

import reflex as rx

from ..core.api import PrepareDataAPIClient

logger = logging.getLogger(__name__)


class DatasetSelectionState(rx.State):
    """Tracks the dataset selected for injection into a load test."""

    selected_dataset_id: str = ""
    selected_dataset_name: str = ""
    selected_dataset_columns: list[str] = []
    datasets_list: list[dict] = []

    def load_datasets(self) -> None:
        try:
            data = PrepareDataAPIClient().list_datasets(status="completed")
            self.datasets_list = [{"id": d.dataset_id, "name": d.name, "columns": d.columns} for d in data]
        except Exception as e:
            logger.error(f"Failed to load datasets: {e}")
            self.datasets_list = []

    def on_select_dataset(self, dataset_id: str) -> None:
        """Select a dataset by its ID (rx.select.root passes item value)."""
        if not dataset_id:
            self.selected_dataset_id = ""
            self.selected_dataset_name = ""
            self.selected_dataset_columns = []
            return
        for d in self.datasets_list:
            if d["id"] == dataset_id:
                self.selected_dataset_id = d["id"]
                self.selected_dataset_name = d["name"]
                self.selected_dataset_columns = d["columns"]
                return
