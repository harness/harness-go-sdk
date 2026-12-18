package nextgen

// IacmWorkspaceDestroySettingsRequest schedules destruction using the
// workspace's assigned destroy pipeline. Supply either a delay pair or a
// YYYY-MM-DD date for each scheduled action.
type IacmWorkspaceDestroySettingsRequest struct {
	PipelineId        string `json:"pipeline_id"`
	Provisioner       string `json:"provisioner,omitempty"`
	DestroyDelayValue int32  `json:"destroy_delay_value,omitempty"`
	DestroyDelayUnit  string `json:"destroy_delay_unit,omitempty"`
	DestroyOnDate     string `json:"destroy_on_date,omitempty"`
	DeleteWorkspace   bool   `json:"delete_workspace"`
	DeleteDelayValue  int32  `json:"delete_delay_value,omitempty"`
	DeleteDelayUnit   string `json:"delete_delay_unit,omitempty"`
	DeleteOnDate      string `json:"delete_on_date,omitempty"`
}

// IacmWorkspaceDestroySettingsResponse describes the effective schedule.
// TTLValue and TTLUnit correspond to the destroy_delay_* request fields.
// DestroyAt and DeleteAt can contain display text rather than timestamps.
type IacmWorkspaceDestroySettingsResponse struct {
	Enabled          bool   `json:"enabled"`
	PipelineId       string `json:"pipeline_id,omitempty"`
	Provisioner      string `json:"provisioner,omitempty"`
	Source           string `json:"source,omitempty"`
	TriggerId        string `json:"trigger_id,omitempty"`
	TTLValue         int32  `json:"ttl_value,omitempty"`
	TTLUnit          string `json:"ttl_unit,omitempty"`
	DestroyOnDate    string `json:"destroy_on_date,omitempty"`
	DestroyAt        string `json:"destroy_at,omitempty"`
	DeleteWorkspace  bool   `json:"delete_workspace"`
	DeleteDelayValue int32  `json:"delete_delay_value,omitempty"`
	DeleteDelayUnit  string `json:"delete_delay_unit,omitempty"`
	DeleteOnDate     string `json:"delete_on_date,omitempty"`
	DeleteAt         string `json:"delete_at,omitempty"`
}

// IacmWorkspaceDestroySettingsResult is the status returned by PUT and DELETE.
type IacmWorkspaceDestroySettingsResult struct {
	Status    string `json:"status"`
	DestroyAt string `json:"destroy_at,omitempty"`
	DeleteAt  string `json:"delete_at,omitempty"`
}
