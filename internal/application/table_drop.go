package application

type DropTableRequest struct {
	ConnectionID string `json:"connectionID"`
	Schema       string `json:"schema"`
	Table        string `json:"table"`
	Confirmation string `json:"confirmation"`
}

func dropTableSQL(engine string, req DropTableRequest) CreatePreview {
	if !validTableNames(engine, req.Schema, req.Table) {
		return invalidTableNames()
	}
	statement := "DROP TABLE " + qualifiedTableName(engine, req.Schema, req.Table)
	if engine == enginePostgres {
		statement += " RESTRICT"
	}
	return CreatePreview{SQL: statement}
}

func (s *Service) PreviewTableDrop(req DropTableRequest) CreatePreview {
	c, fail := s.connection(req.ConnectionID)
	if fail != nil {
		return CreatePreview{Error: fail}
	}
	return dropTableSQL(c.info.Engine, req)
}

func (s *Service) StartTableDrop(req DropTableRequest) ActionReply {
	if req.Confirmation != req.Table {
		return ActionReply{Error: failure("validation", "Type the exact table name to confirm deletion.")}
	}
	return s.startTableDDL(req.ConnectionID, func(engine string) CreatePreview { return dropTableSQL(engine, req) },
		"Table deleted.", "drop_unknown", "Deletion could not be confirmed. Refresh the explorer and check the table before taking further action.")
}
