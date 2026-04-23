"""Constants for filters, sorts, and status values."""


class FilterValue:
    """Filter constant values."""

    ALL = "all"
    ACTIVE = "active"
    INACTIVE = "inactive"


class SortField:
    """Sort field constants."""

    CREATED_AT = "created_at"
    NAME = "name"
    STATUS = "status"
    UPDATED_AT = "updated_at"


class RunStatus:
    """Run status constants."""

    QUEUED = "queued"
    RUNNING = "running"
    COMPLETED = "completed"
    FAILED = "failed"
    STOPPED = "stopped"

    @classmethod
    def all(cls):
        """Return all status values."""
        return [cls.QUEUED, cls.RUNNING, cls.COMPLETED, cls.FAILED, cls.STOPPED]


class HTTPMethod:
    """HTTP method constants."""

    GET = "GET"
    POST = "POST"
    PUT = "PUT"
    PATCH = "PATCH"
    DELETE = "DELETE"
    HEAD = "HEAD"
    OPTIONS = "OPTIONS"

    @classmethod
    def all(cls):
        """Return all HTTP method values."""
        return [cls.GET, cls.POST, cls.PUT, cls.DELETE, cls.PATCH, cls.HEAD, cls.OPTIONS]


class Protocol:
    """Protocol type constants."""

    HTTP = "http"
    GRPC = "grpc"
    GRAPHQL = "graphql"
    SOAP = "soap"
    WEBSOCKET = "websocket"

    @classmethod
    def all(cls):
        """Return all protocol values."""
        return [cls.HTTP, cls.GRPC, cls.GRAPHQL, cls.SOAP, cls.WEBSOCKET]


class LoadProfile:
    """Load profile constants."""

    SMOKE = "smoke"
    LOAD = "load"
    STRESS = "stress"
    SPIKE = "spike"
    SOAK = "soak"
    CUSTOM = "custom"

    @classmethod
    def all(cls):
        """Return all load profile values."""
        return [cls.SMOKE, cls.LOAD, cls.STRESS, cls.SPIKE, cls.SOAK, cls.CUSTOM]


class LoadMode:
    """Load mode constants (how to distribute load)."""

    WORKERS = "workers"
    RPS = "rps"

    @classmethod
    def all(cls):
        """Return all load mode values."""
        return [cls.WORKERS, cls.RPS]


class RunMode:
    """Run mode constants."""

    SINGLE = "single"
    SCHEDULED = "scheduled"


class ImportStrategy:
    """Import strategy constants."""

    SINGLE = "single"
    ROUND_ROBIN = "round-robin"
    RANDOM = "random"

    @classmethod
    def all(cls):
        """Return all import strategy values."""
        return [cls.SINGLE, cls.ROUND_ROBIN, cls.RANDOM]


class ImportMode:
    """Import mode constants."""

    SINGLE = "single"
    MULTI = "multi"

    @classmethod
    def all(cls):
        """Return all import mode values."""
        return [cls.SINGLE, cls.MULTI]


class BodyContentType:
    """Body content type constants."""

    NONE = "none"
    JSON = "json"
    TEXT = "text"
    FORM_DATA = "form-data"
    URLENCODED = "urlencoded"
    RAW = "raw"

    @classmethod
    def all(cls):
        """Return all body content type values."""
        return [cls.NONE, cls.JSON, cls.TEXT, cls.FORM_DATA, cls.URLENCODED, cls.RAW]


class ParameterCollection:
    """Parameter collection constants."""

    PATH_PARAMS = "path_params"
    QUERY_PARAMS = "query_params"
    HEADERS = "headers"
    BODY_FIELDS = "body_fields"
