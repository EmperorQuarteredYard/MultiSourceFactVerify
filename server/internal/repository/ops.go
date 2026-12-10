package repository

import (
	"context"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// DomainRules 返回指定 kind 的域名规则（black / white）。
func (r *Repository) DomainRules(ctx context.Context, kinds []string) ([]DomainRule, error) {
	var out []DomainRule
	q := r.DB.WithContext(ctx).Where("status = 'active'")
	if len(kinds) > 0 {
		q = q.Where("kind IN ?", kinds)
	}
	err := q.Find(&out).Error
	return out, err
}

// AddErrorEvent 写错误归因。
func (r *Repository) AddErrorEvent(ctx context.Context, m *ErrorEvent) error {
	return r.DB.WithContext(ctx).Create(m).Error
}

// ErrorEvent 对应 error_events 表。
type ErrorEvent struct {
	ID               int64          `gorm:"column:id;primaryKey;autoIncrement"`
	TraceID          string         `gorm:"column:trace_id"`
	Code             string         `gorm:"column:code"`
	Class            string         `gorm:"column:class"`
	BatchID          *string        `gorm:"column:batch_id"`
	AnnotationTaskID *int64         `gorm:"column:annotation_task_id"`
	Cause            string         `gorm:"column:cause"`
	DiagnosisJSON    datatypes.JSON `gorm:"column:diagnosis_json"`
	CreatedAt        time.Time      `gorm:"column:created_at"`
}

func (ErrorEvent) TableName() string { return "error_events" }

var _ = gorm.ErrRecordNotFound
