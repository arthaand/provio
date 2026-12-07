package service

import (
	"context"
	"sentrix/api/internal/insight/models"
	"sentrix/api/internal/insight/repository"
)

type OpsCoreService struct {
	repo *repository.OpsCoreRepository
}

func NewOpsCoreService(repo *repository.OpsCoreRepository) *OpsCoreService {
	return &OpsCoreService{
		repo: repo,
	}
}

func (s *OpsCoreService) GetP95Performance(ctx context.Context) ([]models.OpsP95Performance, error) {
	return s.repo.GetP95Performance(ctx)
}

func (s *OpsCoreService) GetCityShipping(ctx context.Context) ([]models.OpsCityShipping, error) {
	return s.repo.GetCityShipping(ctx)
}

func (s *OpsCoreService) GetProcessingTrend(ctx context.Context) ([]models.OpsProcessingTrend, error) {
	return s.repo.GetProcessingTrend(ctx)
}

func (s *OpsCoreService) GetSLARisk(ctx context.Context) ([]models.OpsSLARisk, error) {
	return s.repo.GetSLARisk(ctx)
}

func (s *OpsCoreService) GetCityReturnRate(ctx context.Context) ([]models.OpsCityReturnRate, error) {
	return s.repo.GetCityReturnRate(ctx)
}

func (s *OpsCoreService) GetCourierPerformance(ctx context.Context) ([]models.OpsCourierPerformance, error) {
	return s.repo.GetCourierPerformance(ctx)
}

func (s *OpsCoreService) GetStatusDistribution(ctx context.Context) ([]models.OpsStatusDistribution, error) {
	return s.repo.GetStatusDistribution(ctx)
}

func (s *OpsCoreService) GetSummary(ctx context.Context) (*models.OpsCoreSummary, error) {
	// Simple summary aggregation
	var summary models.OpsCoreSummary

	p95, _ := s.repo.GetP95Performance(ctx)
	shipping, _ := s.repo.GetCityShipping(ctx)
	sla, _ := s.repo.GetSLARisk(ctx)
	returns, _ := s.repo.GetCityReturnRate(ctx)

	var totalP95 float64
	for _, p := range p95 {
		totalP95 += p.P95Time
	}
	if len(p95) > 0 {
		summary.AvgProcessingTime = totalP95 / float64(len(p95))
	}

	var totalShipping float64
	for _, sh := range shipping {
		totalShipping += sh.ShippingTime
	}
	if len(shipping) > 0 {
		summary.AvgShippingTime = totalShipping / float64(len(shipping))
	}

	for _, s := range sla {
		if s.SLAStatus == "🚨 High Risk" {
			summary.TotalSLAHighRisk++
		}
	}

	for _, r := range returns {
		if r.Status == "🚨 High Risk" {
			summary.TotalReturnHighRisk++
		}
	}

	return &summary, nil
}
