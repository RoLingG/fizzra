package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/rolingg/fizzra/backend/internal/model"
	"github.com/rolingg/fizzra/backend/internal/rule"
)

// ListRules 返回所有规则，内置的和自定义的
func (s *Service) ListRules(ctx context.Context) ([]model.Rule, error) {
	return s.Data.Rules().List()
}

// RuleInput 创建或更新规则的入参
type RuleInput struct {
	Name     string   `json:"name" binding:"required"`
	Severity string   `json:"severity"`
	Message  string   `json:"message"`
	Advice   string   `json:"advice"`
	Patterns []string `json:"patterns"`
	Paths    []string `json:"paths"`
	Exclude  []string `json:"exclude"`
	Enabled  *bool    `json:"enabled"`
}

// CreateRule 添加一条自定义规则
func (s *Service) CreateRule(ctx context.Context, in RuleInput) (*model.Rule, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: name is required", ErrInvalid)
	}
	if len(in.Patterns) == 0 {
		return nil, fmt.Errorf("%w: at least one pattern is required", ErrInvalid)
	}
	if _, err := s.Data.Rules().GetByName(name); err == nil {
		return nil, fmt.Errorf("%w: a rule named %q already exists", ErrConflict, name)
	}

	// 严格解析，ParseSeverity 从不失败，旧的 Valid() 检查因此是死代码，
	// severity: "banana" 会被静默存成 warning。悄悄跑在错误等级上的规则比拒绝保存更糟
	severity := model.SeverityWarning
	if in.Severity != "" {
		parsed, err := model.ParseSeverityStrict(in.Severity)
		if err != nil {
			return nil, fmt.Errorf("%w: %s", ErrInvalid, err.Error())
		}
		severity = parsed
	}

	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}

	r := &model.Rule{
		ID:        model.NewID("rul"),
		Name:      name,
		Analyzer:  "custom",
		Severity:  severity,
		Message:   in.Message,
		Advice:    in.Advice,
		Patterns:  in.Patterns,
		Paths:     defaultPaths(in.Paths),
		Exclude:   in.Exclude,
		Enabled:   enabled,
		Builtin:   false,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	// 先编译再落库，非法的正则绝不能进数据库
	if err := validateRuleCompiles(r); err != nil {
		return nil, err
	}
	if err := s.Data.Rules().Create(r); err != nil {
		return nil, err
	}
	return r, nil
}

// UpdateRule 编辑已有规则
func (s *Service) UpdateRule(ctx context.Context, id string, in RuleInput) (*model.Rule, error) {
	r, err := s.Data.Rules().Get(id)
	if err != nil {
		return nil, err
	}

	if in.Severity != "" {
		parsed, err := model.ParseSeverityStrict(in.Severity)
		if err != nil {
			return nil, fmt.Errorf("%w: %s", ErrInvalid, err.Error())
		}
		r.Severity = parsed
	}
	if in.Message != "" {
		r.Message = in.Message
	}
	if in.Advice != "" {
		r.Advice = in.Advice
	}
	if len(in.Patterns) > 0 {
		r.Patterns = in.Patterns
	}
	if in.Paths != nil {
		r.Paths = in.Paths
	}
	if in.Exclude != nil {
		r.Exclude = in.Exclude
	}
	if in.Enabled != nil {
		r.Enabled = *in.Enabled
	}
	if in.Name != "" && in.Name != r.Name {
		if r.Builtin {
			return nil, fmt.Errorf("%w: built-in rules cannot be renamed", ErrInvalid)
		}
		if existing, err := s.Data.Rules().GetByName(in.Name); err == nil && existing.ID != id {
			return nil, fmt.Errorf("%w: a rule named %q already exists", ErrConflict, in.Name)
		}
		r.Name = in.Name
	}

	if err := validateRuleCompiles(r); err != nil {
		return nil, err
	}
	if err := s.Data.Rules().Update(r); err != nil {
		return nil, err
	}
	return r, nil
}

// DeleteRule 删除一条自定义规则，内置规则只能停用，保留它们让全新安装总有可用基线
func (s *Service) DeleteRule(ctx context.Context, id string) error {
	r, err := s.Data.Rules().Get(id)
	if err != nil {
		return err
	}
	if r.Builtin {
		return fmt.Errorf("%w: built-in rules cannot be deleted; disable it instead", ErrInvalid)
	}
	return s.Data.Rules().Delete(id)
}

// ToggleRule 翻转规则的启用状态
func (s *Service) ToggleRule(ctx context.Context, id string, enabled bool) (*model.Rule, error) {
	r, err := s.Data.Rules().Get(id)
	if err != nil {
		return nil, err
	}
	r.Enabled = enabled
	if err := s.Data.Rules().Update(r); err != nil {
		return nil, err
	}
	return r, nil
}

// validateRuleCompiles 在正则进数据库之前先检查它们
func validateRuleCompiles(r *model.Rule) error {
	eng := rule.New([]model.Rule{*r})
	if skipped := eng.Skipped(); len(skipped) > 0 {
		return fmt.Errorf("%w: %s", ErrInvalid, skipped[0].Error())
	}
	return nil
}

// ValidateRule 暴露模式校验，命令行 `fizzra rules check` 因此可以空跑一套规则而不落任何数据
func (s *Service) ValidateRule(r model.Rule) (bool, error) {
	if err := validateRuleCompiles(&r); err != nil {
		return false, err
	}
	return true, nil
}
