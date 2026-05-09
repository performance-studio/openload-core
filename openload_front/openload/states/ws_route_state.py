"""WebSocket route CRUD state — parent of GrpcRouteState and LoadTestState."""

from copy import deepcopy

from ..shared.models.load_test_config import (
    ExtractorConfig,
    InjectionConfig,
    WebSocketRouteConfig,
    default_kv_item,
    default_ws_route,
)
from .http_route_state import HttpRouteState


class WsRouteState(HttpRouteState):
    ws_routes: list[WebSocketRouteConfig] = [default_ws_route()]
    ws_failure_percentage: str = "5"

    def set_ws_failure_percentage(self, value: str) -> None:
        self.ws_failure_percentage = value

    def add_ws_route(self) -> None:
        routes = deepcopy(self.ws_routes)
        routes.append(WebSocketRouteConfig())
        self.ws_routes = routes

    def remove_ws_route(self, index: int) -> None:
        routes = deepcopy(self.ws_routes)
        if len(routes) == 1:
            routes[0] = WebSocketRouteConfig()
        else:
            routes.pop(index)
        self.ws_routes = routes

    def update_ws_route(self, index: int, field: str, value: str) -> None:
        routes = deepcopy(self.ws_routes)
        setattr(routes[index], field, value)
        self.ws_routes = routes

    def add_ws_header(self, route_index: int) -> None:
        routes = deepcopy(self.ws_routes)
        routes[route_index].headers.append(default_kv_item())
        self.ws_routes = routes

    def remove_ws_header(self, route_index: int, header_index: int) -> None:
        routes = deepcopy(self.ws_routes)
        if 0 <= header_index < len(routes[route_index].headers):
            routes[route_index].headers.pop(header_index)
        self.ws_routes = routes

    def update_ws_header(self, route_index: int, header_index: int, field: str, value: str) -> None:
        routes = deepcopy(self.ws_routes)
        setattr(routes[route_index].headers[header_index], field, value)
        self.ws_routes = routes

    def add_ws_extractor(self, route_index: int) -> None:
        routes = deepcopy(self.ws_routes)
        routes[route_index].extractors.append(ExtractorConfig())
        self.ws_routes = routes

    def remove_ws_extractor(self, route_index: int, extractor_index: int) -> None:
        routes = deepcopy(self.ws_routes)
        if 0 <= extractor_index < len(routes[route_index].extractors):
            routes[route_index].extractors.pop(extractor_index)
        self.ws_routes = routes

    def update_ws_extractor(self, route_index: int, extractor_index: int, field: str, value: str) -> None:
        routes = deepcopy(self.ws_routes)
        setattr(routes[route_index].extractors[extractor_index], field, value)
        self.ws_routes = routes

    def add_ws_injection(self, route_index: int) -> None:
        routes = deepcopy(self.ws_routes)
        routes[route_index].injections.append(InjectionConfig())
        self.ws_routes = routes

    def remove_ws_injection(self, route_index: int, injection_index: int) -> None:
        routes = deepcopy(self.ws_routes)
        if 0 <= injection_index < len(routes[route_index].injections):
            routes[route_index].injections.pop(injection_index)
        self.ws_routes = routes

    def update_ws_injection(self, route_index: int, injection_index: int, field: str, value: str) -> None:
        routes = deepcopy(self.ws_routes)
        setattr(routes[route_index].injections[injection_index], field, value)
        self.ws_routes = routes
