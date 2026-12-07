package service

import (
	"context"
	"sentrix/api/internal/insight/repository"
)

type DashboardService struct {
	repo *repository.DashboardRepository
}

func NewDashboardService(repo *repository.DashboardRepository) *DashboardService {
	return &DashboardService{repo: repo}
}

func (s *DashboardService) GetKPISummary(ctx context.Context) (*repository.KPISummary, error) {
	return s.repo.GetKPISummary(ctx)
}
