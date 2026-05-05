"""Base class for protocol plugins."""

from abc import ABC, abstractmethod

import reflex as rx


class ProtocolPlugin(ABC):
    """Base class for protocol-specific UI and behavior."""

    protocol_name: str
    label: str
    icon: str = "zap"

    @abstractmethod
    def render_config_form(self) -> rx.Component:
        """Render protocol-specific configuration form."""
        pass

    @abstractmethod
    def render_routes_editor(self) -> rx.Component:
        """Render protocol-specific routes/endpoints editor."""
        pass

    @abstractmethod
    def validate_routes(self, routes: list[dict]) -> bool:
        """Validate routes for this protocol."""
        pass
