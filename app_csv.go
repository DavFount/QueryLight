package main

import (
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"querylight/internal/application"
)

func (a *App) ChooseCSVImport(inspectionID string) application.CSVSourceReply {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Choose CSV to import", Filters: []runtime.FileFilter{{DisplayName: "CSV and delimited text", Pattern: "*.csv;*.tsv;*.txt"}},
	})
	if err != nil {
		return application.CSVSourceReply{Error: &application.Failure{Code: "file_dialog", Message: "Could not open the CSV file picker."}}
	}
	if path == "" {
		return application.CSVSourceReply{Cancelled: true}
	}
	return a.service.LoadCSVSource(inspectionID, path)
}

func (a *App) PreviewCSVImport(req application.CSVImportRequest) application.CSVPreviewReply {
	return a.service.PreviewCSVImport(req)
}

func (a *App) StartCSVImport(req application.CSVImportRequest) application.ActionReply {
	return a.service.StartCSVImport(req)
}

func (a *App) ReleaseCSVSource(token string) { a.service.ReleaseCSVSource(token) }
