package service

import (
	"context"
	"sentrix/api/internal/insight/models"
	"sentrix/api/internal/insight/repository"
)

type RiskGuardService struct {
	repo *repository.RiskGuardRepository
}

func NewRiskGuardService(repo *repository.RiskGuardRepository) *RiskGuardService {
	return &RiskGuardService{repo: repo}
}

func (s *RiskGuardService) GetProductReturnRisk(ctx context.Context) ([]models.RiskProductReturn, error) {
	return s.repo.GetProductReturnRisk(ctx)
}

func (s *RiskGuardService) GetSLARiskAlert(ctx context.Context) ([]models.RiskSLAAlerter, error) {
	return s.repo.GetSLARiskAlert(ctx)
}

func (s *RiskGuardService) GetCityRisk(ctx context.Context) ([]models.RiskCityAnalysis, error) {
	return s.repo.GetCityRisk(ctx)
}

func (s *RiskGuardService) GetSalesTrendRisk(ctx context.Context) ([]models.RiskSalesTrend, error) {
	return s.repo.GetSalesTrendRisk(ctx)
}

func (s *RiskGuardService) GetRevenueDropRisk(ctx context.Context) ([]models.RiskRevenueDrop, error) {
	return s.repo.GetRevenueDropRisk(ctx)
}

func (s *RiskGuardService) GetSKUReturnRisk(ctx context.Context, productName string) ([]models.RiskSKUReturn, error) {
	return s.repo.GetSKUReturnRisk(ctx, productName)
}

func (s *RiskGuardService) GetSKUCannibalization(ctx context.Context) ([]models.RiskSKUCannibalization, error) {
	return s.repo.GetSKUCannibalization(ctx)
}

func (s *RiskGuardService) GetCityReturnDetails(ctx context.Context, city string) ([]models.RiskSKUReturn, error) {
	return s.repo.GetCityReturnDetails(ctx, city)
}

func (s *RiskGuardService) GetDeadStockRisk(ctx context.Context, merchantID string) ([]models.RiskDeadStock, error) {
	return s.repo.GetDeadStockRisk(ctx, merchantID)
}
