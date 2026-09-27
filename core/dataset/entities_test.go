package dataset

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestDataset_TableName(t *testing.T) {
	ds := Dataset{}
	assert.Equal(t, "datasets", ds.TableName())
}

func TestDataset_Fields(t *testing.T) {
	now := time.Now()
	ds := Dataset{
		ID:             1,
		DatasetID:      "ds_123",
		Name:           "Test Dataset",
		Description:    "A test dataset",
		TargetURL:      "https://api.example.com",
		CollectMode:    "repeat",
		RepeatCount:    10,
		BatchArrayPath: "$.data",
		RowCount:       100,
		Status:         StatusCompleted,
		Version:        2,
		Scope:          "global",
		Visibility:     "owner",
		RetentionDays:  30,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	assert.Equal(t, "ds_123", ds.DatasetID)
	assert.Equal(t, "Test Dataset", ds.Name)
	assert.Equal(t, "repeat", ds.CollectMode)
	assert.Equal(t, StatusCompleted, ds.Status)
	assert.Equal(t, 100, ds.RowCount)
}

func TestDataset_WithProjectAndService(t *testing.T) {
	ds := Dataset{
		DatasetID: "ds_1",
		ProjectID: func() *uint { v := uint(42); return &v }(),
		ServiceID: func() *uint { v := uint(99); return &v }(),
		ProjectIID: "proj1",
		ServiceIID: "svc1",
	}

	assert.NotNil(t, ds.ProjectID)
	assert.Equal(t, uint(42), *ds.ProjectID)
	assert.Equal(t, "proj1", ds.ProjectIID)
}

func TestDataset_WithSoftDelete(t *testing.T) {
	now := time.Now()
	ds := Dataset{
		DatasetID: "ds_1",
		DeletedAt: &now,
	}

	assert.NotNil(t, ds.DeletedAt)
}

func TestDataset_BatchMode(t *testing.T) {
	ds := Dataset{
		DatasetID:      "ds_batch",
		CollectMode:    "batch",
		BatchArrayPath: "$.items[*]",
		TargetURL:      "https://api.example.com/data",
	}

	assert.Equal(t, "batch", ds.CollectMode)
	assert.Contains(t, ds.BatchArrayPath, "$")
}

func TestDataset_JSONFields(t *testing.T) {
	ds := Dataset{
		DatasetID:      "ds_1",
		RoutesJSON:     `[{"method":"GET","path":"/"}]`,
		ExtractorsJSON: `[{"source":"body","rule":"$.id"}]`,
		ColumnsJSON:    `["id","name","email"]`,
		RowsJSON:       `[[1,"John","john@example.com"]]`,
	}

	assert.NotEmpty(t, ds.RoutesJSON)
	assert.NotEmpty(t, ds.ExtractorsJSON)
	assert.NotEmpty(t, ds.ColumnsJSON)
}

func TestDataset_ErrorMessage(t *testing.T) {
	ds := Dataset{
		DatasetID:   "ds_1",
		Status:      StatusFailed,
		ErrorMessage: "Connection timeout",
	}

	assert.Equal(t, StatusFailed, ds.Status)
	assert.Equal(t, "Connection timeout", ds.ErrorMessage)
}

func TestDataset_DefaultValues(t *testing.T) {
	ds := Dataset{
		DatasetID: "ds_1",
	}

	// Default values from gorm tags
	assert.Equal(t, "", ds.CollectMode) // default:'repeat' in DB
	assert.Equal(t, 0, ds.RepeatCount)  // default:1 in DB
	assert.Equal(t, "", ds.Status)      // default:'draft' in DB
}
