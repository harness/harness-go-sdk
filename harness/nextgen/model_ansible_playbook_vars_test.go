package nextgen

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IAC-11541: the IaCM API returns Ansible playbook vars and env_vars as JSON
// objects keyed by variable key. The generated models typed both as a plain
// string, so decoding a playbook failed on those fields. The generated client
// only surfaces decode errors for non-2xx responses, so callers such as the
// Terraform provider silently got empty variables back.

// playbookWithVarsBody is the shape the server returns for a playbook with
// variables, including the null file_name it sends for non-file variables.
const playbookWithVarsBody = `{
	"identifier": "playbook1",
	"name": "playbook1",
	"repository_path": "playbooks/site.yaml",
	"vars": {
		"app_port": {"key": "app_port", "uuid": "u-1", "value": "8080", "file_name": null, "value_type": "string"}
	},
	"env_vars": {
		"APP_ENV": {"key": "APP_ENV", "uuid": "u-2", "value": "dev", "file_name": null, "value_type": "string"},
		"API_TOKEN": {"key": "API_TOKEN", "uuid": "u-3", "value": "api_token", "file_name": null, "value_type": "secret"}
	}
}`

func assertPlaybookVars(t *testing.T, vars, envVars map[string]AnsibleVariable) {
	t.Helper()

	assert.Equal(t, map[string]AnsibleVariable{
		"app_port": {Key: "app_port", Uuid: "u-1", Value: "8080", ValueType: "string"},
	}, vars)
	assert.Equal(t, map[string]AnsibleVariable{
		"APP_ENV":   {Key: "APP_ENV", Uuid: "u-2", Value: "dev", ValueType: "string"},
		"API_TOKEN": {Key: "API_TOKEN", Uuid: "u-3", Value: "api_token", ValueType: "secret"},
	}, envVars)
}

func TestPlaybookResponses_VarsDeserializedFromObjects(t *testing.T) {
	testCases := map[string]struct {
		decode func([]byte) (vars, envVars map[string]AnsibleVariable, err error)
	}{
		"Given a create response - then vars and env_vars decode into maps": {
			decode: func(b []byte) (map[string]AnsibleVariable, map[string]AnsibleVariable, error) {
				var resp CreatePlaybookResponse
				err := json.Unmarshal(b, &resp)
				return resp.Vars, resp.EnvVars, err
			},
		},
		"Given a show response - then vars and env_vars decode into maps": {
			decode: func(b []byte) (map[string]AnsibleVariable, map[string]AnsibleVariable, error) {
				var resp ShowPlaybookResponse
				err := json.Unmarshal(b, &resp)
				return resp.Vars, resp.EnvVars, err
			},
		},
		"Given a list entry - then vars and env_vars decode into maps": {
			decode: func(b []byte) (map[string]AnsibleVariable, map[string]AnsibleVariable, error) {
				var playbook HarnessIacmPlaybook
				err := json.Unmarshal(b, &playbook)
				return playbook.Vars, playbook.EnvVars, err
			},
		},
	}

	for desc, tc := range testCases {
		tc := tc
		t.Run(desc, func(t *testing.T) {
			vars, envVars, err := tc.decode([]byte(playbookWithVarsBody))
			require.NoError(t, err)
			assertPlaybookVars(t, vars, envVars)
		})
	}
}

func TestPlaybookResponses_NoVarsDecodeAsEmpty(t *testing.T) {
	var resp ShowPlaybookResponse
	require.NoError(t, json.Unmarshal([]byte(`{"identifier":"playbook1","name":"playbook1"}`), &resp))

	assert.Empty(t, resp.Vars)
	assert.Empty(t, resp.EnvVars)
}

// Goes through the generated client rather than json.Unmarshal: a decode error
// on a 200 is dropped there, which is how the variables went missing unnoticed.
func TestAnsibleShowPlaybook_ReturnsVarsFromObjectResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(playbookWithVarsBody))
	}))
	t.Cleanup(server.Close)

	client := newTestClient(server.URL)
	playbook, _, err := client.AnsibleApi.AnsibleShowPlaybook(context.Background(), "org1", "proj1", "playbook1", "acc1")
	require.NoError(t, err)

	assertPlaybookVars(t, playbook.Vars, playbook.EnvVars)
}
