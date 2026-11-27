package main

import (
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"querylight/internal/application"
)

const connectionFileExtension = ".querylight-connection.json"

var connectionFileFilter = []runtime.FileFilter{{DisplayName: "Querylight connection files", Pattern: "*.json"}}

func (a *App) ListProfiles() application.ProfilesReply {
	return a.profiles.List()
}

func (a *App) SaveProfile(req application.SaveProfileRequest) application.ProfileReply {
	return a.profiles.Save(req)
}

func (a *App) DeleteProfile(id string) application.ActionReply {
	return a.profiles.Delete(id)
}

func (a *App) ConnectSaved(id string, expected application.ConnectionProfile, testOnly bool) application.ConnectionReply {
	return a.profiles.ConnectSaved(a.service, id, expected, testOnly)
}

func (a *App) ImportProfile() application.ProfileReply {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Import Querylight connection", Filters: connectionFileFilter,
	})
	if err != nil {
		return application.ProfileReply{Error: &application.Failure{Code: "file_dialog", Message: "Could not open the connection file picker."}}
	}
	if path == "" {
		return application.ProfileReply{Cancelled: true}
	}
	return a.profiles.Import(path)
}

func (a *App) ExportProfile(id string) application.ProfileReply {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title: "Export connection settings", DefaultFilename: "connection" + connectionFileExtension, Filters: connectionFileFilter,
	})
	if err != nil {
		return application.ProfileReply{Error: &application.Failure{Code: "file_dialog", Message: "Could not open the destination picker."}}
	}
	if path == "" {
		return application.ProfileReply{Cancelled: true}
	}
	if filepath.Ext(path) == "" {
		path += connectionFileExtension
	}
	// The filter is a convenience. Permit any explicitly chosen JSON name.
	if !strings.EqualFold(filepath.Ext(path), ".json") {
		return application.ProfileReply{Error: &application.Failure{Code: "export", Message: "Use a .json filename for the connection export."}}
	}
	return application.ProfileReply{Error: a.profiles.Export(id, path)}
}
