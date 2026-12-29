package nextgen

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IAC-11584: remote inventories read their hosts, groups and group_vars from a
// git location. Harness stores only that location (remote_source) and the
// inventory vars.

const remoteInventoryData = `{
	"remote_source": {
		"repository": "ansible-inventories",
		"repository_branch": "main",
		"repository_connector": "account.github",
		"repository_path": "inventories/prod/hosts.yml"
	},
	"vars": {
		"env": {"key": "env", "value": "prod", "value_type": "string"}
	}
}`

func TestRemoteInventory_Decodes(t *testing.T) {
	var inv RemoteInventory
	require.NoError(t, json.Unmarshal([]byte(remoteInventoryData), &inv))

	assert.Equal(t, &RemoteSource{
		Repository:          "ansible-inventories",
		RepositoryBranch:    "main",
		RepositoryConnector: "account.github",
		RepositoryPath:      "inventories/prod/hosts.yml",
	}, inv.RemoteSource)
	assert.Equal(t, map[string]AnsibleVariable{
		"env": {Key: "env", Value: "prod", ValueType: "string"},
	}, inv.Vars)
}

func TestAnsibleCreateInventory_SendsRemoteSource(t *testing.T) {
	var body []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(server.Close)

	req := CreateInventoryRequest{
		Identifier: "inv1",
		Name:       "inv1",
		Type_:      "remote",
		RemoteSource: &RemoteSource{
			Repository:     "ansible-inventories",
			RepositoryPath: "hosts.yml",
		},
	}
	_, _, err := newTestClient(server.URL).AnsibleApi.AnsibleCreateInventory(context.Background(), req, "acc1", "org1", "proj1")
	require.NoError(t, err)

	var got map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(body, &got))
	assert.JSONEq(t, `"remote"`, string(got["type"]))
	assert.JSONEq(t, `{"repository":"ansible-inventories","repository_path":"hosts.yml"}`, string(got["remote_source"]))
	assert.NotContains(t, got, "plugin_options")
}

func TestAnsibleUpdateInventoryRemote(t *testing.T) {
	var method, path string
	var body []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(server.Close)

	req := UpdateInventoryRemoteRequest{RemoteSource: &RemoteSource{
		Repository:       "ansible-inventories",
		RepositoryCommit: "abc10ed",
		RepositoryPath:   "inventories/prod",
	}}
	_, err := newTestClient(server.URL).AnsibleApi.AnsibleUpdateInventoryRemote(context.Background(), req, "acc1", "org1", "proj1", "inv1")
	require.NoError(t, err)

	assert.Equal(t, http.MethodPut, method)
	assert.Equal(t, "/iacm/api/orgs/org1/projects/proj1/ansible/inventory/inv1/remote", path)
	assert.JSONEq(t, `{"remote_source":{"repository":"ansible-inventories","repository_commit":"abc10ed","repository_path":"inventories/prod"}}`, string(body))
}
