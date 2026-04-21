"""Scenario manager abstraction to reduce state dispatch boilerplate."""

from copy import deepcopy
from typing import Any
from .state import HTTPRouteConfig


class ScenarioManager:
    """Manages active scenario selection and route/extractor/injection access."""

    def __init__(self, get_active_id: callable, http_routes: list, scenarios: list):
        """
        Initialize manager with state getter and collections.

        Args:
            get_active_id: callable returning current active_scenario_id
            http_routes: reference to LoadTestState.http_routes
            scenarios: reference to LoadTestState.scenarios
        """
        self.get_active_id = get_active_id
        self.http_routes = http_routes
        self.scenarios = scenarios

    def get_active_routes(self) -> list[HTTPRouteConfig]:
        """Get HTTP routes for currently active scenario."""
        active_id = self.get_active_id()
        if active_id == "main":
            return deepcopy(self.http_routes)
        for sc in self.scenarios:
            if sc.scenario_id == active_id:
                return deepcopy(sc.http_routes)
        return [HTTPRouteConfig()]  # Default empty route

    def set_active_routes(self, routes: list[HTTPRouteConfig]) -> None:
        """Set HTTP routes for currently active scenario."""
        active_id = self.get_active_id()
        if active_id == "main":
            self.http_routes = routes
        else:
            scenarios = deepcopy(self.scenarios)
            for sc in scenarios:
                if sc.scenario_id == active_id:
                    sc.http_routes = routes
                    break
            self.scenarios = scenarios

    def get_active_extractors(self) -> list:
        """Get extractors for currently active scenario."""
        routes = self.get_active_routes()
        return routes[0].extractors if routes else []

    def get_active_injections(self) -> list:
        """Get injections for currently active scenario."""
        routes = self.get_active_routes()
        return routes[0].injections if routes else []

    def get_active_body_params(self) -> list:
        """Get body params for currently active scenario."""
        routes = self.get_active_routes()
        return routes[0].body_params if routes else []

    def get_active_body_fields(self) -> list:
        """Get body fields for currently active scenario."""
        routes = self.get_active_routes()
        if routes and hasattr(routes[0], 'body_payload'):
            return routes[0].body_payload.fields
        return []
