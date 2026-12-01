package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/rolingg/fizzra/backend/internal/model"
	"github.com/rolingg/fizzra/backend/internal/quality"
	"github.com/rolingg/fizzra/backend/internal/store"
)

// GetGate 返回项目的门禁，回退到全局默认值
func (s *Service) GetGate(ctx context.Context, projectID string) (*model.QualityGate, error) {
	gate, err := s.Data.QualityGates().Get(projectID)
	if err == nil {
		return gate, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	// 从配置临时推导出一个门禁，界面因此总有值可显示
	return &model.QualityGate{
		ID:            "default",
		ProjectID:     projectID,
		MinScore:      s.Cfg.Quality.MinScore,
		MaxCritical:   s.Cfg.Quality.MaxCritical,
		MaxHigh:       s.Cfg.Quality.MaxHigh,
		MaxComplexity: s.Cfg.Quality.MaxComplexity,
		MinCoverage:   s.Cfg.Quality.MinCoverage,
		Enabled:       true,
	}, nil
}

// SaveGate 持久化门禁
func (s *Service) SaveGate(ctx context.Context, projectID string, in model.QualityGate) (*model.QualityGate, error) {
	if _, err := s.Data.Projects().Get(projectID); err != nil {
		return nil, err
	}

	if in.MinScore < 0 || in.MinScore > 100 {
		return nil, fmt.Errorf("%w: minScore must be between 0 and 100", ErrInvalid)
	}
	if in.MinCoverage < 0 || in.MinCoverage > 100 {
		return nil, fmt.Errorf("%w: minCoverage must be between 0 and 100", ErrInvalid)
	}
	if in.MaxCritical < 0 || in.MaxHigh < 0 || in.MaxComplexity < 0 {
		return nil, fmt.Errorf("%w: thresholds cannot be negative", ErrInvalid)
	}

	gate, err := s.Data.QualityGates().Get(projectID)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		gate = &model.QualityGate{ID: model.NewID("gat"), ProjectID: projectID}
	}

	gate.MinScore = in.MinScore
	gate.MaxCritical = in.MaxCritical
	gate.MaxHigh = in.MaxHigh
	gate.MaxComplexity = in.MaxComplexity
	gate.MinCoverage = in.MinCoverage
	gate.FailOnWarning = in.FailOnWarning
	gate.Enabled = in.Enabled

	if err := s.Data.QualityGates().Save(gate); err != nil {
		return nil, err
	}
	return gate, nil
}

// GateFromModel 把存储的门禁转成求值器用的类型
func GateFromModel(g *model.QualityGate) quality.Gate {
	if g == nil {
		return quality.DefaultGate()
	}
	return quality.Gate{
		MinScore:      g.MinScore,
		MaxCritical:   g.MaxCritical,
		MaxHigh:       g.MaxHigh,
		MaxComplexity: g.MaxComplexity,
		MinCoverage:   g.MinCoverage,
		FailOnWarning: g.FailOnWarning,
		Enabled:       g.Enabled,
	}
}
