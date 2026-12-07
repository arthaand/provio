package service

import (
	"context"
	"log/slog"
	"sentrix/api/internal/insight/models"
	"sentrix/api/internal/insight/repository"
	"sync"
	"time"
)

type SalesProService struct {
	repo *repository.SalesProRepository
}

func NewSalesProService(repo *repository.SalesProRepository) *SalesProService {
	return &SalesProService{
		repo: repo,
	}
}

func (s *SalesProService) GetDashboardData(ctx context.Context) (*models.SalesProDashboardData, error) {
	// Apply a hard deadline so heavy parallel queries don't hang the connection indefinitely.
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	var data models.SalesProDashboardData
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error

	// Helper to handle goroutines
	runQuery := func(name string, queryFunc func() error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := queryFunc()
			if err != nil {
				mu.Lock()
				slog.Error("Failed to execute query", "query", name, "err", err)
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
			}
		}()
	}

	runQuery("MovingSalesInduk", func() error {
		res, err := s.repo.GetMovingSalesInduk(ctx)
		if err == nil {
			mu.Lock()
			data.MovingSalesInduk = res
			mu.Unlock()
		}
		return err
	})

	runQuery("MovingSalesVariasi", func() error {
		res, err := s.repo.GetMovingSalesVariasi(ctx)
		if err == nil {
			mu.Lock()
			data.MovingSalesVariasi = res
			mu.Unlock()
		}
		return err
	})

	runQuery("VariasiTerlaris", func() error {
		res, err := s.repo.GetVariasiTerlaris(ctx)
		if err == nil {
			mu.Lock()
			data.VariasiTerlaris = res
			mu.Unlock()
		}
		return err
	})

	runQuery("RangeHarga", func() error {
		res, err := s.repo.GetRangeHarga(ctx)
		if err == nil {
			mu.Lock()
			data.RangeHarga = res
			mu.Unlock()
		}
		return err
	})

	runQuery("PerformaInduk", func() error {
		res, err := s.repo.GetPerformaInduk(ctx)
		if err == nil {
			mu.Lock()
			data.PerformaInduk = res
			mu.Unlock()
		}
		return err
	})

	runQuery("PerformaVariasi", func() error {
		res, err := s.repo.GetPerformaVariasi(ctx)
		if err == nil {
			mu.Lock()
			data.PerformaVariasi = res
			mu.Unlock()
		}
		return err
	})

	runQuery("DailyRevenueTrend", func() error {
		res, _, err := s.GetDailyTrend(ctx, 1, 1000)
		if err == nil {
			mu.Lock()
			data.DailyRevenueTrend = res
			mu.Unlock()
		}
		return err
	})

	runQuery("TotalIklan", func() error {
		res, err := s.repo.GetTotalIklan(ctx)
		if err == nil {
			mu.Lock()
			data.TotalIklan = res
			mu.Unlock()
		}
		return err
	})

	wg.Wait()

	if firstErr != nil {
		return nil, firstErr
	}

	return &data, nil
}

func (s *SalesProService) GetDailyTrend(ctx context.Context, page, pageSize int) ([]models.DailyRevenue, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 1000 // For charts, get all
	}
	offset := (page - 1) * pageSize
	return s.repo.GetDailyRevenueTrend(ctx, pageSize, offset)
}
func (s *SalesProService) GetDailyProductDetails(ctx context.Context, date string, page, pageSize int) ([]models.DailyProductDetail, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 10
	}
	offset := (page - 1) * pageSize
	return s.repo.GetDailyProductDetails(ctx, date, pageSize, offset)
}

func (s *SalesProService) GetRevenueByCity(ctx context.Context) ([]models.RevenueByCity, error) {
	return s.repo.GetRevenueByCity(ctx)
}

func (s *SalesProService) GetAOVPerUser(ctx context.Context) (*models.AOVPerUser, error) {
	return s.repo.GetAOVPerUser(ctx)
}

func (s *SalesProService) GetAOVRange(ctx context.Context) ([]models.AOVRange, error) {
	return s.repo.GetAOVRange(ctx)
}
