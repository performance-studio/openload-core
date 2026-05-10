"""HTTP route CRUD state — parent of WsRouteState and LoadTestState."""

from copy import deepcopy

import reflex as rx

from ..shared.models.load_test_config import (
    HTTPRouteConfig,
    ValidatorConfig,
    default_kv_item,
    default_route,
)
from .dataset_state import DatasetSelectionState


class HttpRouteState(DatasetSelectionState):
    http_routes: list[HTTPRouteConfig] = [default_route()]

    def add_http_route(self) -> None:
        routes = deepcopy(self.http_routes)
        routes.append(default_route())
        self.http_routes = routes

    def remove_http_route(self, index: int) -> None:
        routes = deepcopy(self.http_routes)
        if len(routes) == 1:
            routes[0] = default_route()
        else:
            routes.pop(index)
        self.http_routes = routes

    def update_http_route(self, index: int, field: str, value: str) -> None:
        routes = deepcopy(self.http_routes)
        setattr(routes[index], field, value)
        self.http_routes = routes

    def add_http_route_item(self, route_index: int, collection: str) -> None:
        routes = deepcopy(self.http_routes)
        getattr(routes[route_index], collection).append(default_kv_item())
        self.http_routes = routes

    def remove_http_route_item(self, route_index: int, collection: str, item_index: int) -> None:
        routes = deepcopy(self.http_routes)
        getattr(routes[route_index], collection).pop(item_index)
        self.http_routes = routes

    def update_http_route_item(
        self, route_index: int, collection: str, item_index: int, field: str, value: str
    ) -> None:
        routes = deepcopy(self.http_routes)
        setattr(getattr(routes[route_index], collection)[item_index], field, value)
        self.http_routes = routes

    def set_body_content_type(self, route_index: int, value: str) -> None:
        routes = deepcopy(self.http_routes)
        routes[route_index].body_payload.content_type = value
        self.http_routes = routes

    def set_body_text(self, route_index: int, value: str) -> None:
        routes = deepcopy(self.http_routes)
        routes[route_index].body_payload.text_body = value
        self.http_routes = routes

    def add_body_field(self, route_index: int) -> None:
        routes = deepcopy(self.http_routes)
        routes[route_index].body_payload.fields.append(default_kv_item())
        self.http_routes = routes

    def remove_body_field(self, route_index: int, field_index: int) -> None:
        routes = deepcopy(self.http_routes)
        if routes[route_index].body_payload.fields:
            routes[route_index].body_payload.fields.pop(field_index)
        self.http_routes = routes

    def update_body_field(self, route_index: int, field_index: int, field_name: str, value: str) -> None:
        routes = deepcopy(self.http_routes)
        setattr(routes[route_index].body_payload.fields[field_index], field_name, value)
        self.http_routes = routes

    def add_http_validator(self, route_index: int) -> None:
        routes = deepcopy(self.http_routes)
        routes[route_index].validators.append(ValidatorConfig())
        self.http_routes = routes

    def remove_http_validator(self, route_index: int, idx: int) -> None:
        routes = deepcopy(self.http_routes)
        if 0 <= idx < len(routes[route_index].validators):
            routes[route_index].validators.pop(idx)
        self.http_routes = routes

    def update_http_validator(self, route_index: int, idx: int, field: str, value: str) -> None:
        routes = deepcopy(self.http_routes)
        setattr(routes[route_index].validators[idx], field, value)
        self.http_routes = routes
