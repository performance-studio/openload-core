package dataset

import (
	"fmt"
	"math/rand"
	"time"
)

type Dataset struct {
	ID             uint       `gorm:"primaryKey"`
	DatasetID      string     `gorm:"uniqueIndex;not null"`
	Name           string     `gorm:"not null"`
	Description    string
	RoutesJSON     string     `gorm:"type:text"`
	ExtractorsJSON string     `gorm:"type:text"`
	TargetURL      string
	CollectMode    string     `gorm:"default:'repeat'"`
	RepeatCount    int        `gorm:"default:1"`
	BatchArrayPath string
	PreRoutesJSON  string     `gorm:"type:text"`
	PostRoutesJSON string     `gorm:"type:text"`
	ColumnsJSON    string     `gorm:"type:text"`
	RowsJSON       string     `gorm:"type:text"`
	RowCount       int        `gorm:"default:0"`
	Status         string     `gorm:"default:'draft'"`
	ErrorMessage   string
	Version        int        `gorm:"default:1"`
	Scope          string     `gorm:"default:'global'"`
	Visibility     string     `gorm:"default:'owner'"`
	RetentionDays  int        `gorm:"default:0"`
	ProjectID      *uint      `gorm:"index"`
	ServiceID      *uint      `gorm:"index"`
	ProjectIID     string     `gorm:"-"`
	ServiceIID     string     `gorm:"-"`
	CreatedAt      time.Time
	UpdatedAt      time.Time
	DeletedAt      *time.Time `gorm:"softDelete"`
}

func (Dataset) TableName() string {
	return "datasets"
}

func GenerateDatasetID() string {
	return fmt.Sprintf("ds_%d_%d", time.Now().UnixNano(), rand.Uint32())
}
