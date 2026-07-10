"""Tests for API client error handling and error field propagation."""

from unittest.mock import MagicMock, patch

import httpx
import pytest


# ---------------------------------------------------------------------------
# Helpers
# ---------------------------------------------------------------------------

def _mock_response(status_code: int, json_body) -> httpx.Response:
    """Build a minimal httpx.Response without making a real request."""
    response = MagicMock(spec=httpx.Response)
    response.status_code = status_code
    response.json.return_value = json_body
    response.text = str(json_body)
    if status_code >= 400:
        response.raise_for_status.side_effect = httpx.HTTPStatusError(
            message=f"HTTP {status_code}",
            request=MagicMock(),
            response=response,
        )
    else:
        response.raise_for_status.return_value = None
    return response


def _network_error() -> httpx.ConnectError:
    return httpx.ConnectError("Connection refused")


# ---------------------------------------------------------------------------
# AnalyticsAPIClient
# ---------------------------------------------------------------------------

class TestAnalyticsClientGetRuns:
    """get_runs() must return RunsResponse with error set on failure."""

    def _call(self, mock_get_return, **kwargs):
        from openload.core.api.analytics_client import AnalyticsAPIClient

        mock_client = MagicMock()
        mock_client.get.return_value = mock_get_return

        with (
            patch.object(AnalyticsAPIClient, "_get_client", return_value=mock_client),
            patch.object(AnalyticsAPIClient, "_get_base_url", return_value="http://localhost:8182"),
        ):
            return AnalyticsAPIClient.get_runs(**kwargs)

    def _call_with_error(self, side_effect, **kwargs):
        from openload.core.api.analytics_client import AnalyticsAPIClient

        mock_client = MagicMock()
        mock_client.get.side_effect = side_effect

        with (
            patch.object(AnalyticsAPIClient, "_get_client", return_value=mock_client),
            patch.object(AnalyticsAPIClient, "_get_base_url", return_value="http://localhost:8182"),
        ):
            return AnalyticsAPIClient.get_runs(**kwargs)

    def test_success_returns_empty_error(self):
        resp = self._call(
            _mock_response(200, {"runs": [], "total": 0, "page": 1, "page_size": 10}),
            page=1, page_size=10,
        )
        assert resp.error == ""

    def test_network_error_sets_error_field(self):
        resp = self._call_with_error(_network_error())
        assert resp.error != ""
        assert resp.runs == []
        assert resp.total == 0

    def test_http_status_error_sets_error_field(self):
        resp = self._call(_mock_response(500, {"detail": "internal error"}))
        assert resp.error != ""
        assert resp.runs == []

    def test_network_error_preserves_pagination_params(self):
        resp = self._call_with_error(_network_error(), page=3, page_size=25)
        assert resp.page == 3
        assert resp.page_size == 25


class TestAnalyticsClientGetRun:
    """get_run() must return None and log on failure."""

    def test_network_error_returns_none(self):
        from openload.core.api.analytics_client import AnalyticsAPIClient

        mock_client = MagicMock()
        mock_client.get.side_effect = _network_error()

        with (
            patch.object(AnalyticsAPIClient, "_get_client", return_value=mock_client),
            patch.object(AnalyticsAPIClient, "_get_base_url", return_value="http://localhost:8182"),
        ):
            result = AnalyticsAPIClient.get_run("run_abc")

        assert result is None

    def test_http_404_returns_none(self):
        from openload.core.api.analytics_client import AnalyticsAPIClient

        mock_client = MagicMock()
        mock_client.get.return_value = _mock_response(404, {"detail": "not found"})

        with (
            patch.object(AnalyticsAPIClient, "_get_client", return_value=mock_client),
            patch.object(AnalyticsAPIClient, "_get_base_url", return_value="http://localhost:8182"),
        ):
            result = AnalyticsAPIClient.get_run("run_missing")

        assert result is None


class TestRunEntityKindNormalization:
    """RunEntity must normalise protocol kinds used by analytics views."""

    def test_ws_alias_normalises_to_websocket(self):
        from openload.shared.models import RunEntity

        entity = RunEntity.model_validate({"run_id": "run_1", "name": "WS run", "kind": "ws"})

        assert entity.kind == "websocket"

    def test_missing_kind_defaults_to_http(self):
        from openload.shared.models import RunEntity

        entity = RunEntity.model_validate({"run_id": "run_2", "name": "Default run"})

        assert entity.kind == "http"


class TestAnalyticsClientBatchGetRuns:
    """batch_get_runs() must return empty dict and log on failure."""

    def test_network_error_returns_empty_dict(self):
        from openload.core.api.analytics_client import AnalyticsAPIClient

        mock_client = MagicMock()
        mock_client.post.side_effect = _network_error()

        with (
            patch.object(AnalyticsAPIClient, "_get_client", return_value=mock_client),
            patch.object(AnalyticsAPIClient, "_get_base_url", return_value="http://localhost:8182"),
        ):
            result = AnalyticsAPIClient.batch_get_runs(["run_a", "run_b"])

        assert result == {}


# ---------------------------------------------------------------------------
# ProjectAPIClient
# ---------------------------------------------------------------------------

class TestProjectClientListProjectsPaginated:
    """list_projects_paginated() must return ProjectsResponse with error set on failure."""

    def _call_with_error(self, side_effect):
        from openload.core.api.project_client import ProjectAPIClient

        mock_client = MagicMock()
        mock_client.get.side_effect = side_effect

        with (
            patch.object(ProjectAPIClient, "_get_client", return_value=mock_client),
            patch.object(ProjectAPIClient, "_get_base_url", return_value="http://localhost:8182"),
        ):
            return ProjectAPIClient.list_projects_paginated(page=1, page_size=20)

    def test_network_error_sets_error_field(self):
        resp = self._call_with_error(_network_error())
        assert resp.error != ""
        assert resp.projects == []
        assert resp.total == 0

    def test_http_500_sets_error_field(self):
        mock_client = MagicMock()
        mock_client.get.return_value = _mock_response(500, {})

        from openload.core.api.project_client import ProjectAPIClient

        with (
            patch.object(ProjectAPIClient, "_get_client", return_value=mock_client),
            patch.object(ProjectAPIClient, "_get_base_url", return_value="http://localhost:8182"),
        ):
            resp = ProjectAPIClient.list_projects_paginated()

        assert resp.error != ""

    def test_success_returns_empty_error(self):
        mock_client = MagicMock()
        mock_client.get.return_value = _mock_response(
            200, {"projects": [], "total": 0, "page": 1, "page_size": 20}
        )

        from openload.core.api.project_client import ProjectAPIClient

        with (
            patch.object(ProjectAPIClient, "_get_client", return_value=mock_client),
            patch.object(ProjectAPIClient, "_get_base_url", return_value="http://localhost:8182"),
        ):
            resp = ProjectAPIClient.list_projects_paginated()

        assert resp.error == ""

    def test_network_error_preserves_pagination(self):
        resp = self._call_with_error(_network_error())
        assert resp.page == 1
        assert resp.page_size == 20


class TestProjectClientGetProject:
    """get_project() must return None on failure."""

    def test_network_error_returns_none(self):
        from openload.core.api.project_client import ProjectAPIClient

        mock_client = MagicMock()
        mock_client.get.side_effect = _network_error()

        with (
            patch.object(ProjectAPIClient, "_get_client", return_value=mock_client),
            patch.object(ProjectAPIClient, "_get_base_url", return_value="http://localhost:8182"),
        ):
            result = ProjectAPIClient.get_project("proj-1")

        assert result is None


# ---------------------------------------------------------------------------
# PagedResponse error field
# ---------------------------------------------------------------------------

class TestPagedResponseErrorField:
    """The error field must be present on all PagedResponse subclasses."""

    def test_runs_response_default_error_empty(self):
        from openload.shared.models.response import RunsResponse
        assert RunsResponse().error == ""

    def test_projects_response_default_error_empty(self):
        from openload.shared.models.response import ProjectsResponse
        assert ProjectsResponse().error == ""

    def test_services_response_default_error_empty(self):
        from openload.shared.models.response import ServicesResponse
        assert ServicesResponse().error == ""

    def test_error_events_response_default_error_empty(self):
        from openload.shared.models.response import ErrorEventsResponse
        assert ErrorEventsResponse().error == ""

    def test_runs_response_accepts_error(self):
        from openload.shared.models.response import RunsResponse
        resp = RunsResponse(error="Connection refused")
        assert resp.error == "Connection refused"

    def test_projects_response_accepts_error(self):
        from openload.shared.models.response import ProjectsResponse
        resp = ProjectsResponse(error="timeout")
        assert resp.error == "timeout"
