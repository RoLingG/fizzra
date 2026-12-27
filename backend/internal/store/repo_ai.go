package store

import "github.com/rolingg/fizzra/backend/internal/model"

type aiInsightRepo struct{ db *DB }

func (r *aiInsightRepo) Create(item *model.AIInsight) error {
	return translateError(r.db.Create(item).Error)
}

func (r *aiInsightRepo) LatestForAnalysis(analysisID, kind string) (*model.AIInsight, error) {
	var out model.AIInsight
	err := r.db.
		Where("analysis_id = ? AND kind = ?", analysisID, kind).
		Order("created_at DESC").
		First(&out).Error
	if err != nil {
		return nil, translateError(err)
	}
	return &out, nil
}

func (r *aiInsightRepo) LatestForIssue(issueID, kind string) (*model.AIInsight, error) {
	var out model.AIInsight
	err := r.db.
		Where("issue_id = ? AND kind = ?", issueID, kind).
		Order("created_at DESC").
		First(&out).Error
	if err != nil {
		return nil, translateError(err)
	}
	return &out, nil
}

func (r *aiInsightRepo) DeleteByProject(projectID string) error {
	return translateError(r.db.Delete(&model.AIInsight{}, "project_id = ?", projectID).Error)
}
