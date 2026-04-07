"""Project and Service data entities (mirroring Go backend models)."""

from dataclasses import dataclass, field


@dataclass
class HTTPURLDef:
    method: str
    path: str
    description: str = ""

    @classmethod
    def from_dict(cls, data: dict) -> "HTTPURLDef":
        return cls(
            method=data.get("method", "GET"),
            path=data.get("path", ""),
            description=data.get("description", ""),
        )


@dataclass
class GRPCMethodDef:
    name: str
    description: str = ""
    request_type: str = ""
    response_type: str = ""

    @classmethod
    def from_dict(cls, data: dict) -> "GRPCMethodDef":
        return cls(
            name=data.get("name", ""),
            description=data.get("description", ""),
            request_type=data.get("request_type", ""),
            response_type=data.get("response_type", ""),
        )


@dataclass
class Service:
    id: int
    project_id: int
    iid: str
    name: str
    description: str = ""
    protocol: str = "http"
    http_base_url: str = ""
    grpc_base_url: str = ""
    http_urls: list = field(default_factory=list)
    grpc_methods: list = field(default_factory=list)
    created_at: str = ""
    updated_at: str = ""

    @classmethod
    def from_dict(cls, data: dict) -> "Service":
        http_urls = [
            HTTPURLDef.from_dict(u) for u in (data.get("http_urls") or [])
        ]
        grpc_methods = [
            GRPCMethodDef.from_dict(m) for m in (data.get("grpc_methods") or [])
        ]
        return cls(
            id=int(data.get("id", 0) or 0),
            project_id=int(data.get("project_id", 0) or 0),
            iid=data.get("iid", ""),
            name=data.get("name", ""),
            description=data.get("description", ""),
            protocol=data.get("protocol", "http"),
            http_base_url=data.get("http_base_url", ""),
            grpc_base_url=data.get("grpc_base_url", ""),
            http_urls=http_urls,
            grpc_methods=grpc_methods,
            created_at=data.get("created_at", ""),
            updated_at=data.get("updated_at", ""),
        )


@dataclass
class Project:
    id: int
    iid: str
    name: str
    description: str = ""
    meta: dict = field(default_factory=dict)
    services: list = field(default_factory=list)
    created_at: str = ""
    updated_at: str = ""

    @classmethod
    def from_dict(cls, data: dict) -> "Project":
        services = [Service.from_dict(s) for s in (data.get("services") or [])]
        return cls(
            id=int(data.get("id", 0) or 0),
            iid=data.get("iid", ""),
            name=data.get("name", ""),
            description=data.get("description", ""),
            meta=data.get("meta") or {},
            services=services,
            created_at=data.get("created_at", ""),
            updated_at=data.get("updated_at", ""),
        )
