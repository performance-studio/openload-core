package dataset

import "errors"

var (
	ErrDatasetNotFound        = errors.New("dataset not found")
	ErrInvalidName            = errors.New("dataset name is required")
	ErrInvalidRoutes          = errors.New("dataset must have at least one route")
	ErrInvalidExtractors      = errors.New("dataset must have at least one extractor")
	ErrInvalidTargetURL       = errors.New("target URL must start with http:// or https://")
	ErrInvalidRegex           = errors.New("invalid regex pattern in extractor")
	ErrRepeatCountOutOfRange  = errors.New("repeat count must be between 1 and 1000")
	ErrInvalidBatchArrayPath  = errors.New("batch_array_path is required in batch mode")
	ErrDatasetNotReady        = errors.New("dataset is currently running")
	ErrDuplicateID            = errors.New("dataset id already exists")
	ErrCorruptData            = errors.New("dataset data is corrupt")
)
