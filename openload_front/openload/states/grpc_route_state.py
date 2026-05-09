"""gRPC route CRUD state — parent of LoadTestState."""

from copy import deepcopy

from ..shared.models.load_test_config import (
    ExtractorConfig,
    GRPCRouteConfig,
    InjectionConfig,
    default_grpc_route,
    default_kv_item,
)
from .ws_route_state import WsRouteState


class GrpcRouteState(WsRouteState):
    grpc_routes: list[GRPCRouteConfig] = [default_grpc_route()]

    def add_grpc_route(self) -> None:
        routes = deepcopy(self.grpc_routes)
        routes.append(default_grpc_route())
        self.grpc_routes = routes

    def remove_grpc_route(self, index: int) -> None:
        routes = deepcopy(self.grpc_routes)
        if len(routes) == 1:
            routes[0] = default_grpc_route()
        else:
            routes.pop(index)
        self.grpc_routes = routes

    def update_grpc_route(self, index: int, field: str, value: str) -> None:
        routes = deepcopy(self.grpc_routes)
        setattr(routes[index], field, value)
        self.grpc_routes = routes

    def add_grpc_header(self, route_index: int) -> None:
        routes = deepcopy(self.grpc_routes)
        routes[route_index].headers.append(default_kv_item())
        self.grpc_routes = routes

    def remove_grpc_header(self, route_index: int, header_index: int) -> None:
        routes = deepcopy(self.grpc_routes)
        if 0 <= header_index < len(routes[route_index].headers):
            routes[route_index].headers.pop(header_index)
        self.grpc_routes = routes

    def update_grpc_header(self, route_index: int, header_index: int, field: str, value: str) -> None:
        routes = deepcopy(self.grpc_routes)
        setattr(routes[route_index].headers[header_index], field, value)
        self.grpc_routes = routes

    def add_grpc_extractor(self, route_index: int) -> None:
        routes = deepcopy(self.grpc_routes)
        routes[route_index].extractors.append(ExtractorConfig())
        self.grpc_routes = routes

    def remove_grpc_extractor(self, route_index: int, extractor_index: int) -> None:
        routes = deepcopy(self.grpc_routes)
        if 0 <= extractor_index < len(routes[route_index].extractors):
            routes[route_index].extractors.pop(extractor_index)
        self.grpc_routes = routes

    def update_grpc_extractor(self, route_index: int, extractor_index: int, field: str, value: str) -> None:
        routes = deepcopy(self.grpc_routes)
        setattr(routes[route_index].extractors[extractor_index], field, value)
        self.grpc_routes = routes

    def add_grpc_injection(self, route_index: int) -> None:
        routes = deepcopy(self.grpc_routes)
        routes[route_index].injections.append(InjectionConfig())
        self.grpc_routes = routes

    def remove_grpc_injection(self, route_index: int, injection_index: int) -> None:
        routes = deepcopy(self.grpc_routes)
        if 0 <= injection_index < len(routes[route_index].injections):
            routes[route_index].injections.pop(injection_index)
        self.grpc_routes = routes

    def update_grpc_injection(self, route_index: int, injection_index: int, field: str, value: str) -> None:
        routes = deepcopy(self.grpc_routes)
        setattr(routes[route_index].injections[injection_index], field, value)
        self.grpc_routes = routes
