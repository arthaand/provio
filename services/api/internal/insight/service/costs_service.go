package service

import (
	"context"
	"sentrix/api/internal/insight/models"
	"sentrix/api/internal/insight/repository"
)

type CostsService struct {
	repo *repository.CostsRepository
}

func NewCostsService(repo *repository.CostsRepository) *CostsService {
	return &CostsService{repo: repo}
}

func (s *CostsService) GetCategories(ctx context.Context) ([]models.CostCategory, error) {
	return s.repo.GetCategories(ctx)
}

func (s *CostsService) GetCalculationTypes(ctx context.Context) ([]models.CalculationType, error) {
	return s.repo.GetCalculationTypes(ctx)
}

func (s *CostsService) GetCostSourceTypes(ctx context.Context) ([]models.CostSourceType, error) {
	return s.repo.GetCostSourceTypes(ctx)
}

func (s *CostsService) GetCosts(ctx context.Context, merchantID string, search string, sortBy string, direction string, limit, offset int) ([]models.Cost, int, error) {
	return s.repo.GetCosts(ctx, merchantID, search, sortBy, direction, limit, offset)
}

func (s *CostsService) CreateCost(ctx context.Context, merchantID string, c models.Cost) error {
	return s.repo.CreateCost(ctx, merchantID, c)
}

func (s *CostsService) UpdateCost(ctx context.Context, merchantID string, id int64, c models.Cost) error {
	return s.repo.UpdateCost(ctx, merchantID, id, c)
}

func (s *CostsService) DeleteCost(ctx context.Context, merchantID string, id int64) error {
	return s.repo.DeleteCost(ctx, merchantID, id)
}
