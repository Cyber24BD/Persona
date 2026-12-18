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
