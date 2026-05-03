package dataset

type DatasetExtractorRequest struct {
	Column        string `json:"column"`
	ExtractorType string `json:"extractor_type"`
	Path          string `json:"path"`
}

// DatasetConfig holds the shared config fields used by both create and update requests.
type DatasetConfig struct {
	Name           string                    `json:"name"`
	Description    string                    `json:"description"`
	TargetURL      string                    `json:"target_url"`
	Routes         []map[string]interface{}  `json:"routes"`
	PreRoutes      []map[string]interface{}  `json:"pre_routes,omitempty"`
	PostRoutes     []map[string]interface{}  `json:"post_routes,omitempty"`
	Extractors     []DatasetExtractorRequest `json:"extractors"`
	CollectMode    string                    `json:"collect_mode"`
	RepeatCount    int                       `json:"repeat_count"`
	BatchArrayPath string                    `json:"batch_array_path,omitempty"`
	Scope          string                    `json:"scope"`
	Visibility     string                    `json:"visibility"`
	RetentionDays  int                       `json:"retention_days"`
	ProjectIID     string                    `json:"project_iid,omitempty"`
	ServiceIID     string                    `json:"service_iid,omitempty"`
}

type CreateDatasetRequest struct {
	DatasetConfig
}

type UpdateDatasetRequest struct {
	DatasetConfig
}

type ListDatasetsRequest struct {
	ProjectIID string `query:"project_iid"`
	ServiceIID string `query:"service_iid"`
	Scope      string `query:"scope"`
	Visibility string `query:"visibility"`
	Status     string `query:"status"`
	Search     string `query:"search"`
	Limit      int    `query:"limit" default:"50"`
	Offset     int    `query:"offset" default:"0"`
}

type RowsRequest struct {
	Page     int `query:"page" default:"1"`
	PageSize int `query:"page_size" default:"100"`
}

type DatasetResponse struct {
	DatasetID      string                   `json:"dataset_id"`
	Name           string                   `json:"name"`
	Description    string                   `json:"description"`
	TargetURL      string                   `json:"target_url"`
	Routes         []map[string]interface{} `json:"routes"`
	PreRoutes      []map[string]interface{} `json:"pre_routes"`
	PostRoutes     []map[string]interface{} `json:"post_routes"`
	Extractors     []DatasetExtractorRequest `json:"extractors"`
	CollectMode    string                   `json:"collect_mode"`
	RepeatCount    int                      `json:"repeat_count"`
	BatchArrayPath string                   `json:"batch_array_path,omitempty"`
	Columns        []string                 `json:"columns"`
	SampleRows     []map[string]interface{} `json:"sample_rows"`
	RowCount       int                      `json:"row_count"`
	Status         string                   `json:"status"`
	ErrorMessage   string                   `json:"error_message,omitempty"`
	Version        int                      `json:"version"`
	Scope          string                   `json:"scope"`
	Visibility     string                   `json:"visibility"`
	RetentionDays  int                      `json:"retention_days"`
	ProjectIID     string                   `json:"project_iid,omitempty"`
	ServiceIID     string                   `json:"service_iid,omitempty"`
	CreatedAt      string                   `json:"created_at"`
	UpdatedAt      string                   `json:"updated_at"`
}

type DatasetListItem struct {
	DatasetID   string   `json:"dataset_id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	CollectMode string   `json:"collect_mode"`
	Columns     []string `json:"columns"`
	Scope       string   `json:"scope"`
	Visibility  string   `json:"visibility"`
	RowCount    int      `json:"row_count"`
	Version     int      `json:"version"`
	Status      string   `json:"status"`
	ProjectIID  string   `json:"project_iid,omitempty"`
	ServiceIID  string   `json:"service_iid,omitempty"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

type RowsResponse struct {
	DatasetID string           `json:"dataset_id"`
	Rows      []map[string]any `json:"rows"`
	Total     int              `json:"total"`
	Page      int              `json:"page"`
	PageSize  int              `json:"page_size"`
}

type PreviewResponse struct {
	Rows  []map[string]any `json:"rows"`
	Error string           `json:"error,omitempty"`
}
