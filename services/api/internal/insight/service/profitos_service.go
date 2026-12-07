package service

import (
	"context"
	"sentrix/api/internal/insight/repository"
)

type ProfitOSService struct {
	repo *repository.ProfitOSRepository
}

func (s *ProfitOSService) GetOrderStatuses(ctx context.Context) ([]string, error) {
	return s.repo.GetOrderStatuses(ctx)
}

func NewProfitOSService(repo *repository.ProfitOSRepository) *ProfitOSService {
	return &ProfitOSService{repo: repo}
}

func (s *ProfitOSService) GetProductPerformance(ctx context.Context, status string) ([]repository.ProductPerformance, error) {
	return s.repo.GetProductPerformance(ctx, status)
}

func (s *ProfitOSService) GetProductClustering(ctx context.Context, status string) (map[string][]repository.ProductPerformance, error) {
	return s.repo.GetProductClustering(ctx, status)
}

func (s *ProfitOSService) GetDaysClustering(ctx context.Context, status string) (map[string][]repository.ProductPerformance, error) {
	return s.repo.GetDaysClustering(ctx, status)
}

func (s *ProfitOSService) GetSKUPerformance(ctx context.Context, status string) ([]repository.SKUPerformance, error) {
	return s.repo.GetSKUPerformance(ctx, status)
}

func (s *ProfitOSService) GetSKUClustering(ctx context.Context, status string) (map[string][]repository.SKUPerformance, error) {
	return s.repo.GetSKUClustering(ctx, status)
}

func (s *ProfitOSService) GetBCGMatrix(ctx context.Context, groupBy string, status string) ([]repository.BCGProduct, error) {
	return s.repo.GetBCGMatrix(ctx, groupBy, status)
}

func (s *ProfitOSService) GetParetoAnalysis(ctx context.Context, status string) ([]repository.ParetoProduct, error) {
	return s.repo.GetParetoAnalysis(ctx, status)
}

func (s *ProfitOSService) GetCOGSDetail(ctx context.Context, status string) ([]repository.COGSDetail, error) {
	return s.repo.GetCOGSDetail(ctx, status)
}

func (s *ProfitOSService) GetDailyProfitTrend(ctx context.Context, status string) ([]repository.DailyProfitTrend, error) {
	return s.repo.GetDailyProfitTrend(ctx, status)
}

func (s *ProfitOSService) GetProcessingDetail(ctx context.Context, status string) ([]repository.ProcessingDetail, error) {
	return s.repo.GetProcessingDetail(ctx, status)
}

func (s *ProfitOSService) GetTotalOrdersCount(ctx context.Context, status string) (int, error) {
	return s.repo.GetTotalOrdersCount(ctx, status)
}

func (s *ProfitOSService) GetInternalCosts(ctx context.Context) ([]repository.InternalCost, error) {
	return s.repo.GetInternalCosts(ctx)
}
