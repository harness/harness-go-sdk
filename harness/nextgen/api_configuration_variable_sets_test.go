package nextgen

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordedRequest struct {
	method, path string
	body         []byte
}

func recordingServer(t *testing.T, status int, response string) (*httptest.Server, *recordedRequest) {
	t.Helper()
	rec := &recordedRequest{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.method, rec.path = r.Method, r.URL.Path
		rec.body, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)
	return server, rec
}

const configurationVariableSetResponse = `{
	"account": "acc1",
	"org": "org1",
	"project": "proj1",
	"identifier": "web_defaults",
	"name": "Web defaults",
	"type": "ansible",
	"environment_variables": {
		"ANSIBLE_HOST_KEY_CHECKING": {"key": "ANSIBLE_HOST_KEY_CHECKING", "value": "false", "value_type": "string"}
	},
	"variables": {
		"http_port": {"key": "http_port", "value": "8080", "value_type": "number"},
		"db_password": {"key": "db_password", "value": "account.db_pass", "value_type": "secret"}
	}
}`

func TestConfigurationVariableSetsCreateProjLevel(t *testing.T) {
	server, rec := recordingServer(t, http.StatusCreated, configurationVariableSetResponse)

	req := CreateConfigurationVariableSetRequestProjScope{
		Identifier: "web_defaults",
		Name:       "Web defaults",
		Type_:      "ansible",
		Variables: map[string]ConfigurationVariableSetVar{
			"http_port": {Key: "http_port", Value: "8080", ValueType: "number"},
		},
	}
	resp, _, err := newTestClient(server.URL).ConfigurationVariableSetsApi.ConfigurationVariableSetsCreateConfigurationVariableSetProjLevel(context.Background(), req, "acc1", "org1", "proj1")
	require.NoError(t, err)

	assert.Equal(t, http.MethodPost, rec.method)
	assert.Equal(t, "/iacm/api/orgs/org1/projects/proj1/configuration-variable-set", rec.path)
	assert.JSONEq(t, `{
		"identifier": "web_defaults",
		"name": "Web defaults",
		"type": "ansible",
		"variables": {"http_port": {"key": "http_port", "value": "8080", "value_type": "number"}}
	}`, string(rec.body))

	assert.Equal(t, "web_defaults", resp.Identifier)
	assert.Equal(t, "ansible", resp.Type_)
	assert.Equal(t, "account.db_pass", resp.Variables["db_password"].Value)
	assert.Equal(t, "secret", resp.Variables["db_password"].ValueType)
	assert.Equal(t, "false", resp.EnvironmentVariables["ANSIBLE_HOST_KEY_CHECKING"].Value)
}

func TestConfigurationVariableSetsPaths(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name   string
		method string
		path   string
		status int
		call   func(c *APIClient) error
	}{
		{"get account", http.MethodGet, "/iacm/api/configuration-variable-set/vs1", http.StatusOK, func(c *APIClient) error {
			_, _, err := c.ConfigurationVariableSetsApi.ConfigurationVariableSetsGetConfigurationVariableSetAccountLevel(ctx, "vs1", "acc1")
			return err
		}},
		{"get org", http.MethodGet, "/iacm/api/orgs/org1/configuration-variable-set/vs1", http.StatusOK, func(c *APIClient) error {
			_, _, err := c.ConfigurationVariableSetsApi.ConfigurationVariableSetsGetConfigurationVariableSetOrgLevel(ctx, "org1", "vs1", "acc1")
			return err
		}},
		{"get project", http.MethodGet, "/iacm/api/orgs/org1/projects/proj1/configuration-variable-set/vs1", http.StatusOK, func(c *APIClient) error {
			_, _, err := c.ConfigurationVariableSetsApi.ConfigurationVariableSetsGetConfigurationVariableSetProjLevel(ctx, "org1", "proj1", "vs1", "acc1")
			return err
		}},
		{"create account", http.MethodPost, "/iacm/api/configuration-variable-set", http.StatusCreated, func(c *APIClient) error {
			_, _, err := c.ConfigurationVariableSetsApi.ConfigurationVariableSetsCreateConfigurationVariableSetAccountLevel(ctx, CreateConfigurationVariableSetRequestAccScope{Identifier: "vs1", Name: "vs1"}, "acc1")
			return err
		}},
		{"create org", http.MethodPost, "/iacm/api/orgs/org1/configuration-variable-set", http.StatusCreated, func(c *APIClient) error {
			_, _, err := c.ConfigurationVariableSetsApi.ConfigurationVariableSetsCreateConfigurationVariableSetOrgLevel(ctx, CreateConfigurationVariableSetRequestOrgScope{Identifier: "vs1", Name: "vs1"}, "acc1", "org1")
			return err
		}},
		{"update account", http.MethodPut, "/iacm/api/configuration-variable-set/vs1", http.StatusOK, func(c *APIClient) error {
			_, _, err := c.ConfigurationVariableSetsApi.ConfigurationVariableSetsUpdateConfigurationVariableSetAccountLevel(ctx, UpdateConfigurationVariableSetRequestAccountScope{Name: "vs1"}, "acc1", "vs1")
			return err
		}},
		{"update org", http.MethodPut, "/iacm/api/orgs/org1/configuration-variable-set/vs1", http.StatusOK, func(c *APIClient) error {
			_, _, err := c.ConfigurationVariableSetsApi.ConfigurationVariableSetsUpdateConfigurationVariableSetOrgLevel(ctx, UpdateConfigurationVariableSetRequestOrgScope{Name: "vs1"}, "acc1", "org1", "vs1")
			return err
		}},
		{"update project", http.MethodPut, "/iacm/api/orgs/org1/projects/proj1/configuration-variable-set/vs1", http.StatusOK, func(c *APIClient) error {
			_, _, err := c.ConfigurationVariableSetsApi.ConfigurationVariableSetsUpdateConfigurationVariableSetProjLevel(ctx, UpdateConfigurationVariableSetRequestProjScope{Name: "vs1"}, "acc1", "org1", "proj1", "vs1")
			return err
		}},
		{"delete account", http.MethodDelete, "/iacm/api/configuration-variable-set/vs1", http.StatusNoContent, func(c *APIClient) error {
			_, err := c.ConfigurationVariableSetsApi.ConfigurationVariableSetsDeleteConfigurationVariableSetAccountLevel(ctx, "vs1", "acc1")
			return err
		}},
		{"delete org", http.MethodDelete, "/iacm/api/orgs/org1/configuration-variable-set/vs1", http.StatusNoContent, func(c *APIClient) error {
			_, err := c.ConfigurationVariableSetsApi.ConfigurationVariableSetsDeleteConfigurationVariableSetOrgLevel(ctx, "org1", "vs1", "acc1")
			return err
		}},
		{"delete project", http.MethodDelete, "/iacm/api/orgs/org1/projects/proj1/configuration-variable-set/vs1", http.StatusNoContent, func(c *APIClient) error {
			_, err := c.ConfigurationVariableSetsApi.ConfigurationVariableSetsDeleteConfigurationVariableSetProjLevel(ctx, "org1", "proj1", "vs1", "acc1")
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := configurationVariableSetResponse
			if tc.status == http.StatusNoContent {
				response = ""
			}
			server, rec := recordingServer(t, tc.status, response)
			require.NoError(t, tc.call(newTestClient(server.URL)))
			assert.Equal(t, tc.method, rec.method)
			assert.Equal(t, tc.path, rec.path)
		})
	}
}

func TestConfigurationVariableSetUpdate_OmitsType(t *testing.T) {
	server, rec := recordingServer(t, http.StatusOK, configurationVariableSetResponse)

	req := UpdateConfigurationVariableSetRequestProjScope{
		Name: "Web defaults",
		EnvironmentVariables: map[string]ConfigurationVariableSetVar{
			"ANSIBLE_HOST_KEY_CHECKING": {Key: "ANSIBLE_HOST_KEY_CHECKING", Value: "false", ValueType: "string"},
		},
	}
	_, _, err := newTestClient(server.URL).ConfigurationVariableSetsApi.ConfigurationVariableSetsUpdateConfigurationVariableSetProjLevel(context.Background(), req, "acc1", "org1", "proj1", "web_defaults")
	require.NoError(t, err)

	assert.JSONEq(t, `{
		"name": "Web defaults",
		"environment_variables": {"ANSIBLE_HOST_KEY_CHECKING": {"key": "ANSIBLE_HOST_KEY_CHECKING", "value": "false", "value_type": "string"}}
	}`, string(rec.body))
}

const attachmentsResponse = `{
	"variable_sets": [
		{"account": "acc1", "org": "", "project": "", "identifier": "base", "name": "Base", "priority": 0, "variable_set": "account.base"},
		{"account": "acc1", "org": "org1", "project": "proj1", "identifier": "web_defaults", "name": "Web defaults", "priority": 1, "variable_set": "web_defaults"}
	]
}`

func TestAnsibleInventoryConfigurationVariableSets(t *testing.T) {
	server, rec := recordingServer(t, http.StatusOK, attachmentsResponse)
	client := newTestClient(server.URL)

	_, err := client.AnsibleApi.AnsibleUpdateInventoryConfigurationVariableSets(context.Background(),
		UpdateInventoryConfigurationVariableSetsRequest{VariableSets: []string{"account.base", "web_defaults"}},
		"acc1", "org1", "proj1", "inv1")
	require.NoError(t, err)
	assert.Equal(t, http.MethodPut, rec.method)
	assert.Equal(t, "/iacm/api/orgs/org1/projects/proj1/ansible/inventory/inv1/configuration-variable-sets", rec.path)
	assert.JSONEq(t, `{"variable_sets":["account.base","web_defaults"]}`, string(rec.body))

	got, _, err := client.AnsibleApi.AnsibleShowInventoryConfigurationVariableSets(context.Background(), "org1", "proj1", "inv1", "acc1")
	require.NoError(t, err)
	assert.Equal(t, http.MethodGet, rec.method)
	assert.Equal(t, "/iacm/api/orgs/org1/projects/proj1/ansible/inventory/inv1/configuration-variable-sets", rec.path)
	require.Len(t, got.VariableSets, 2)
	assert.Equal(t, "account.base", got.VariableSets[0].VariableSet)
	assert.Equal(t, int64(1), got.VariableSets[1].Priority)
	assert.Equal(t, "web_defaults", got.VariableSets[1].VariableSet)
}

func TestAnsiblePlaybookConfigurationVariableSets(t *testing.T) {
	server, rec := recordingServer(t, http.StatusOK, attachmentsResponse)
	client := newTestClient(server.URL)

	_, err := client.AnsibleApi.AnsibleUpdatePlaybookConfigurationVariableSets(context.Background(),
		UpdatePlaybookConfigurationVariableSetsRequest{VariableSets: []string{}},
		"acc1", "org1", "proj1", "pb1")
	require.NoError(t, err)
	assert.Equal(t, http.MethodPut, rec.method)
	assert.Equal(t, "/iacm/api/orgs/org1/projects/proj1/ansible/playbook/pb1/configuration-variable-sets", rec.path)
	assert.JSONEq(t, `{"variable_sets":[]}`, string(rec.body))

	got, _, err := client.AnsibleApi.AnsibleShowPlaybookConfigurationVariableSets(context.Background(), "org1", "proj1", "pb1", "acc1")
	require.NoError(t, err)
	assert.Equal(t, "/iacm/api/orgs/org1/projects/proj1/ansible/playbook/pb1/configuration-variable-sets", rec.path)
	require.Len(t, got.VariableSets, 2)
	assert.Equal(t, "Base", got.VariableSets[0].Name)
}
