package application

type ConnectionConfig struct {
	Engine   string `json:"engine,omitempty"`
	Name     string `json:"name"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	Database string `json:"database"`
	TLS      bool   `json:"tls"`
}
type Failure struct {
	Code           string `json:"code"`
	Message        string `json:"message"`
	SessionLost    bool   `json:"sessionLost"`
	OutcomeUnknown bool   `json:"outcomeUnknown"`
}
type ConnectionInfo struct {
	Engine   string `json:"engine,omitempty"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	Address  string `json:"address"`
	Version  string `json:"version"`
	Database string `json:"database"`
	TLS      bool   `json:"tls"`
}
type ConnectionReply struct {
	Connection *ConnectionInfo `json:"connection"`
	Error      *Failure        `json:"error"`
}
type ActionReply struct {
	HistoryError *Failure `json:"historyError,omitempty"`
	ID           string   `json:"id"`
	Error        *Failure `json:"error"`
}
type TableInfo struct {
	Name string `json:"name"`
	Type string `json:"type"`
}
type MetadataReply struct {
	Schemas []string    `json:"schemas"`
	Tables  []TableInfo `json:"tables"`
	Error   *Failure    `json:"error"`
}
type Column struct {
	Name          string `json:"name"`
	Type          string `json:"type"`
	Nullable      bool   `json:"nullable"`
	NullableKnown bool   `json:"nullableKnown"`
}
type Cell struct {
	Kind        string `json:"kind"`
	Value       string `json:"value"`
	Unavailable bool   `json:"unavailable"`
	ByteLength  int    `json:"byteLength"`
}
type QueryResult struct {
	NextOffset   int            `json:"nextOffset,omitempty"`
	Table        *TableMetadata `json:"table,omitempty"`
	Columns      []Column       `json:"columns"`
	Rows         [][]Cell       `json:"rows"`
	Truncated    bool           `json:"truncated"`
	Notice       string         `json:"notice"`
	AffectedRows string         `json:"affectedRows"`
	ElapsedMS    int64          `json:"elapsedMS"`
}

// Candidate is structural eligibility only, never authorization to write.
// Apply must revalidate metadata, privileges, and original row values.
type TableMetadata struct {
	postgresOID     uint32
	DeleteCandidate bool          `json:"deleteCandidate,omitempty"`
	InsertCandidate bool          `json:"insertCandidate,omitempty"`
	Engine          string        `json:"engine"`
	PrimaryKey      []string      `json:"primaryKey"`
	Columns         []TableColumn `json:"columns"`
	EditCandidate   bool          `json:"editCandidate"`
	ReadOnlyReason  string        `json:"readOnlyReason"`
}
type TableColumn struct {
	postgresOID     uint32
	postgresTypeMod int32
	Insertable      bool   `json:"insertable,omitempty"`
	ReadOnly        bool   `json:"readOnly,omitempty"`
	Name            string `json:"name"`
	DataType        string `json:"dataType"`
	Nullable        bool   `json:"nullable"`
	Generated       bool   `json:"generated"`
	Definition      string `json:"-"`
	Collation       string `json:"-"`
	Extra           string `json:"-"`
}
type ExecutionRequest struct {
	Transaction   string `json:"transaction,omitempty"`
	RecordHistory bool   `json:"recordHistory,omitempty"`
	EditorID      string `json:"editorID"`
	SQL           string `json:"sql"`
	Mode          string `json:"mode"`
}
type OperationView struct {
	TransactionNotice string       `json:"transactionNotice,omitempty"`
	TransactionState  string       `json:"transactionState,omitempty"`
	ID                string       `json:"id"`
	Status            string       `json:"status"`
	Result            *QueryResult `json:"result"`
	Error             *Failure     `json:"error"`
}

// Positions address cells in a server-owned inspection, never database rows.
type DraftChange struct {
	Row    int    `json:"row"`
	Column int    `json:"column"`
	Text   string `json:"text"`
	Null   bool   `json:"null"`
}

type InsertValue struct {
	Column string `json:"column"`
	Mode   string `json:"mode"`
	Text   string `json:"text"`
}

type InsertDraft struct {
	Values []InsertValue `json:"values"`
}

type ApplyRequest struct {
	csvLines     []int
	Deletes      []int         `json:"deletes"`
	Inserts      []InsertDraft `json:"inserts"`
	InspectionID string        `json:"inspectionID"`
	Changes      []DraftChange `json:"changes"`
}
