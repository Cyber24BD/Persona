package main

import (
	"persona/internal/analysis"
	"persona/internal/app"
)

// AnalysisService exposes analysis, reports and the report schedule to the UI.
type AnalysisService struct {
	rt *app.Runtime
}

func NewAnalysisService(rt *app.Runtime) *AnalysisService {
	return &AnalysisService{rt: rt}
}

// GetAnalysis returns the cross-module analysis for a date range preset.
func (s *AnalysisService) GetAnalysis(preset, from, to string) (analysis.Analysis, error) {
	return s.rt.Analysis.GetAnalysis(preset, from, to)
}

// ListReports returns stored progress reports, newest first.
func (s *AnalysisService) ListReports(limit int) ([]analysis.Report, error) {
	return s.rt.Analysis.ListReports(limit)
}

// GetReport returns one report.
func (s *AnalysisService) GetReport(id int64) (analysis.Report, error) {
	return s.rt.Analysis.GetReport(id)
}

// GenerateReport creates or updates the daily or weekly report for now.
func (s *AnalysisService) GenerateReport(kind string, useAI bool) (analysis.Report, error) {
	report, err := s.rt.Analysis.GenerateReport(kind, useAI)
	if err != nil {
		return analysis.Report{}, err
	}
	return report, nil
}

// ExportReport writes a report as Markdown in the exports folder.
func (s *AnalysisService) ExportReport(id int64) (string, error) {
	return s.rt.Analysis.ExportReport(id)
}

// GetSchedule returns the report scheduler settings.
func (s *AnalysisService) GetSchedule() (analysis.ReportSettings, error) {
	return s.rt.Analysis.GetSchedule()
}

// SetSchedule updates the report scheduler settings.
func (s *AnalysisService) SetSchedule(in analysis.ReportSettings) error {
	return s.rt.Analysis.SetSchedule(in)
}

// GetWeeklyReview returns the weekly review wizard data and saved answers.
func (s *AnalysisService) GetWeeklyReview(date string) (analysis.WeeklyReview, error) {
	return s.rt.Analysis.GetWeeklyReview(date)
}

// SaveWeeklyReview saves the wizard answers and updates the weekly report.
func (s *AnalysisService) SaveWeeklyReview(in analysis.WeeklyReviewInput) (analysis.WeeklyReview, error) {
	return s.rt.Analysis.SaveWeeklyReview(in)
}

// DraftWeeklyReview asks the default AI provider for a review draft.
func (s *AnalysisService) DraftWeeklyReview(date string) (analysis.WeeklyReviewDraft, error) {
	return s.rt.Analysis.DraftWeeklyReview(date)
}
