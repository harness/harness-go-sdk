package nextgen

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIacmDriftConfigRequestBody_StartTime(t *testing.T) {
	tests := []struct {
		name     string
		body     interface{}
		expected string
	}{
		{
			name: "workspace without start_time keeps the previous payload",
			body: IacmWorkspaceDriftConfigRequestBody{
				PipelineId: "drift", Provisioner: "opentofu", RunEvery: 1, RunEveryUnit: "hours",
			},
			expected: `{"pipeline_id":"drift","provisioner":"opentofu","run_every":1,"run_every_unit":"hours"}`,
		},
		{
			name: "workspace with start_time",
			body: IacmWorkspaceDriftConfigRequestBody{
				PipelineId: "drift", Provisioner: "opentofu", RunEvery: 1, RunEveryUnit: "days", StartTime: "06:00",
			},
			expected: `{"pipeline_id":"drift","provisioner":"opentofu","run_every":1,"run_every_unit":"days","start_time":"06:00"}`,
		},
		{
			name: "project without start_time keeps the previous payload",
			body: IacmProjectDriftConfigRequestBody{
				PipelineId: "drift", Provisioner: "opentofu", RunEvery: 1, RunEveryUnit: "hours",
			},
			expected: `{"pipeline_id":"drift","provisioner":"opentofu","run_every":1,"run_every_unit":"hours"}`,
		},
		{
			name: "project with start_time",
			body: IacmProjectDriftConfigRequestBody{
				PipelineId: "drift", Provisioner: "opentofu", RunEvery: 1, RunEveryUnit: "days", StartTime: "06:00",
			},
			expected: `{"pipeline_id":"drift","provisioner":"opentofu","run_every":1,"run_every_unit":"days","start_time":"06:00"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual, err := json.Marshal(tt.body)
			require.NoError(t, err)
			require.JSONEq(t, tt.expected, string(actual))
		})
	}
}
