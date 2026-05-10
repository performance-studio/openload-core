"""Protocol plugin system for load testing."""

from .base import ProtocolPlugin
from .grpc import GRPCProtocol
from .http import HTTPProtocol
from .websocket import WebSocketProtocol

# Protocol registry
PROTOCOL_REGISTRY = {
    "http": HTTPProtocol(),
    "grpc": GRPCProtocol(),
    "websocket": WebSocketProtocol(),
}


def get_protocol(name: str) -> ProtocolPlugin | None:
    """Get a protocol plugin by name."""
    return PROTOCOL_REGISTRY.get(name)


def register_protocol(name: str, plugin: ProtocolPlugin) -> None:
    """Register a new protocol plugin."""
    PROTOCOL_REGISTRY[name] = plugin


__all__ = [
    "PROTOCOL_REGISTRY",
    "GRPCProtocol",
    "HTTPProtocol",
    "ProtocolPlugin",
    "WebSocketProtocol",
    "get_protocol",
    "register_protocol",
]
