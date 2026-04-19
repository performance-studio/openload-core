from pydantic import BaseModel
import reflex as rx
from typing import Optional
from copy import deepcopy


class StepData(BaseModel):
    order: int = 0
    name: str = ""
    role: str = "measure"  # setup | measure | teardown
    method: str = "GET"
    path: str = ""
    headers: dict = {}
    body: dict = {}
    extractors: list = []
    injections: list = []
    sla: dict = {}


class ExtractorData(BaseModel):
    source: str = "body"  # body | header | status
    rule: str = ""  # JSONPath or regex
    var_name: str = ""


class InjectionData(BaseModel):
    into: str = "header"  # path | header | body
    key: str = ""
    var_name: str = ""


class SequenceData(BaseModel):
    sequence_id: str = ""
    name: str = ""
    steps: list[StepData] = []
    project_iid: str = ""
    service_iid: str = ""
    created_at: str = ""
    updated_at: str = ""


class SequencesState(rx.State):
    # --- CRUD state ---
    sequences: list[SequenceData] = []
    current_sequence: SequenceData = SequenceData()
    filter_project_iid: str = ""
    filter_service_iid: str = ""
    search_query: str = ""
    is_loading: bool = False
    error_message: str = ""

    # --- Editor state (step editor dialog) ---
    editing_step_index: int = -1  # -1 = new step
    step_name: str = ""
    step_role: str = "measure"
    step_method: str = "GET"
    step_path: str = ""
    step_headers: list[dict] = []
    step_body: str = ""
    step_extractors: list[dict] = []
    step_injections: list[dict] = []
    show_step_editor: bool = False

    # --- UI state ---
    show_create_dialog: bool = False
    seq_edit_name: str = ""
    show_run_modal: bool = False

    def set_search_query(self, value: str) -> None:
        self.search_query = value

    def set_filter_project_iid(self, value: str) -> None:
        self.filter_project_iid = value

    def set_filter_service_iid(self, value: str) -> None:
        self.filter_service_iid = value

    def open_run_modal(self) -> None:
        self.show_run_modal = True

    def close_run_modal(self) -> None:
        self.show_run_modal = False

    def set_seq_edit_name(self, value: str) -> None:
        self.seq_edit_name = value

    def on_mount_list(self) -> None:
        self.is_loading = True
        try:
            from .api import SequenceAPIClient
            sequences = SequenceAPIClient.list_sequences(
                project_iid=self.filter_project_iid if self.filter_project_iid else None,
                service_iid=self.filter_service_iid if self.filter_service_iid else None,
            )
            self.sequences = [SequenceData(**s) for s in sequences]
        except Exception as e:
            self.error_message = str(e)
            self.sequences = []
        finally:
            self.is_loading = False

    def on_mount_detail(self) -> None:
        self.is_loading = True
        try:
            from .api import SequenceAPIClient
            sequence_id = self.router.page.params.get("sequence_id", "")
            seq = SequenceAPIClient.get_sequence(sequence_id)
            self.current_sequence = SequenceData(**seq)
            self.seq_edit_name = self.current_sequence.name
        except Exception as e:
            self.error_message = str(e)
        finally:
            self.is_loading = False

    def open_step_editor(self, step_index: int = -1) -> None:
        if step_index >= 0 and step_index < len(self.current_sequence.steps):
            # Edit existing step
            step = self.current_sequence.steps[step_index]
            self.editing_step_index = step_index
            self.step_name = step.name
            self.step_role = step.role
            self.step_method = step.method
            self.step_path = step.path
            self.step_headers = [
                {"key": k, "value": v} for k, v in (step.headers or {}).items()
            ]
            self.step_body = str(step.body or "")
            self.step_extractors = step.extractors or []
            self.step_injections = step.injections or []
        else:
            # New step
            self.editing_step_index = -1
            self.step_name = ""
            self.step_role = "measure"
            self.step_method = "GET"
            self.step_path = ""
            self.step_headers = []
            self.step_body = ""
            self.step_extractors = []
            self.step_injections = []

        self.show_step_editor = True

    def close_step_editor(self) -> None:
        self.show_step_editor = False

    def add_header(self) -> None:
        headers = deepcopy(self.step_headers)
        headers.append({"key": "", "value": ""})
        self.step_headers = headers

    def remove_header(self, index: int) -> None:
        headers = deepcopy(self.step_headers)
        if 0 <= index < len(headers):
            headers.pop(index)
        self.step_headers = headers

    def add_extractor(self) -> None:
        extractors = deepcopy(self.step_extractors)
        extractors.append({"source": "body", "rule": "", "var_name": ""})
        self.step_extractors = extractors

    def remove_extractor(self, index: int) -> None:
        extractors = deepcopy(self.step_extractors)
        if 0 <= index < len(extractors):
            extractors.pop(index)
        self.step_extractors = extractors

    def add_injection(self) -> None:
        injections = deepcopy(self.step_injections)
        injections.append({"into": "header", "key": "", "var_name": ""})
        self.step_injections = injections

    def remove_injection(self, index: int) -> None:
        injections = deepcopy(self.step_injections)
        if 0 <= index < len(injections):
            injections.pop(index)
        self.step_injections = injections

    def save_step(self) -> None:
        # Build step object
        headers_dict = {}
        for h in self.step_headers:
            if h.get("key"):
                headers_dict[h["key"]] = h.get("value", "")

        try:
            body_dict = {} if not self.step_body else eval(self.step_body)
        except:
            body_dict = {}

        step = StepData(
            order=self.editing_step_index if self.editing_step_index >= 0 else len(
                self.current_sequence.steps
            ),
            name=self.step_name,
            role=self.step_role,
            method=self.step_method,
            path=self.step_path,
            headers=headers_dict,
            body=body_dict,
            extractors=self.step_extractors,
            injections=self.step_injections,
        )

        # Update sequence
        seq = deepcopy(self.current_sequence)
        if self.editing_step_index >= 0:
            seq.steps[self.editing_step_index] = step
        else:
            seq.steps.append(step)
        self.current_sequence = seq
        self.show_step_editor = False

    def delete_step(self, index: int) -> None:
        seq = deepcopy(self.current_sequence)
        if 0 <= index < len(seq.steps):
            seq.steps.pop(index)
            # Reorder
            for i, step in enumerate(seq.steps):
                step.order = i
        self.current_sequence = seq

    def save_sequence(self) -> None:
        from .api import SequenceAPIClient
        try:
            if self.current_sequence.sequence_id:
                # Update
                payload = {
                    "name": self.seq_edit_name,
                    "steps": [s.model_dump() for s in self.current_sequence.steps],
                    "project_iid": self.current_sequence.project_iid,
                    "service_iid": self.current_sequence.service_iid,
                }
                result = SequenceAPIClient.update_sequence(
                    self.current_sequence.sequence_id, payload
                )
                if result.get("ok"):
                    self.current_sequence = SequenceData(**result["data"])
                    self.error_message = ""
                else:
                    self.error_message = result.get("error", "Update failed")
            else:
                # Create (not typical on detail page, but support it)
                pass
        except Exception as e:
            self.error_message = str(e)

    def delete_sequence(self, sequence_id: str) -> None:
        from .api import SequenceAPIClient
        try:
            result = SequenceAPIClient.delete_sequence(sequence_id)
            if result.get("ok"):
                yield rx.redirect("/sequences")
            else:
                self.error_message = result.get("error", "Delete failed")
        except Exception as e:
            self.error_message = str(e)

    @rx.var
    def filtered_sequences(self) -> list[SequenceData]:
        items = self.sequences
        if self.search_query:
            items = [
                s for s in items
                if self.search_query.lower() in s.name.lower()
            ]
        return items

    @rx.var
    def step_count(self) -> int:
        return len(self.current_sequence.steps)

    def submit_run_sequence(self) -> None:
        from .api import SequenceAPIClient
        try:
            payload = {
                "name": self.seq_edit_name or "Sequence Run",
                "load_profile": "baseline",
                "load_mode": "workers",
                "load_value": 10,
                "ramp_up_seconds": 10,
                "duration_seconds": 60,
            }
            result = SequenceAPIClient.run_sequence(
                self.current_sequence.sequence_id, payload
            )
            if result.get("ok"):
                self.error_message = f"Run queued: {result.get('run_id')}"
                self.show_run_modal = False
            else:
                self.error_message = result.get("error", "Failed to queue run")
        except Exception as e:
            self.error_message = str(e)
