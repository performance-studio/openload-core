"""Protocol plugin system for load testing."""

from .base import ProtocolPlugin
from .graphql import GraphQLProtocol
from .http import HTTPProtocol
from .soap import SOAPProtocol
from .websocket import WebSocketProtocol

# Protocol registry
PROTOCOL_REGISTRY = {
    "http": HTTPProtocol(),
    "graphql": GraphQLProtocol(),
    "soap": SOAPProtocol(),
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
    "GraphQLProtocol",
    "HTTPProtocol",
    "ProtocolPlugin",
    "SOAPProtocol",
    "WebSocketProtocol",
    "get_protocol",
    "register_protocol",
]
