package repository

import (
	"context"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type InvoiceDrawRepository struct {
	db *gorm.DB
}

func NewInvoiceDrawRepository(db *gorm.DB) *InvoiceDrawRepository {
	return &InvoiceDrawRepository{db: db}
}

func (r *InvoiceDrawRepository) Upsert(ctx context.Context, draw *model.InvoiceDraw) error {
	return r.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "year"},
				{Name: "start_month"},
			},
			DoUpdates: clause.AssignmentColumns([]string{
				"special_prize",
				"grand_prize",
				"first_prizes",
				"published_at",
				"updated_at",
			}),
		}).
		Create(draw).Error
}

func (r *InvoiceDrawRepository) FindByPeriod(ctx context.Context, year, startMonth int) (*model.InvoiceDraw, error) {
	var draw model.InvoiceDraw
	err := r.db.WithContext(ctx).
		Where("year = ? AND start_month = ?", year, startMonth).
		First(&draw).Error
	if err != nil {
		return nil, err
	}
	return &draw, nil
}

func (r *InvoiceDrawRepository) ListRecent(ctx context.Context, limit int) ([]model.InvoiceDraw, error) {
	var draws []model.InvoiceDraw
	q := r.db.WithContext(ctx).
		Order("year DESC, start_month DESC")
	if limit > 0 {
		q = q.Limit(limit)
	}
	err := q.Find(&draws).Error
	return draws, err
}
