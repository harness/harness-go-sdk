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

// IAC-11589: host-level vars on manual inventories. The server returns every
// host with its vars under a top-level "hosts" key, which is the only place a
// host in no group appears. Its create-host endpoint is an upsert that keeps a
// field sent as null but clears one sent as an empty list.

const manualInventoryWithHostsData = `{
	"groups": {
		"web": {
			"hosts": {
				"web1.example.com": {
					"ansible_port": {"key": "ansible_port", "value": "2222", "value_type": "string"}
				},
				"web2.example.com": null
			}
		}
	},
	"hosts": {
		"web1.example.com": {
			"ansible_port": {"key": "ansible_port", "value": "2222", "value_type": "string"}
		},
		"web2.example.com": null,
		"bastion.example.com": {
			"ansible_user": {"key": "ansible_user", "value": "admin", "value_type": "string"}
		}
	}
}`

func TestManualInventory_DecodesGroupedAndUngroupedHostVars(t *testing.T) {
	var inv ManualInventory
	require.NoError(t, json.Unmarshal([]byte(manualInventoryWithHostsData), &inv))

	assert.Equal(t, AnsibleHost{
		"ansible_port": {Key: "ansible_port", Value: "2222", ValueType: "string"},
	}, inv.Groups["web"].Hosts["web1.example.com"])
	assert.Nil(t, inv.Groups["web"].Hosts["web2.example.com"])
	assert.Equal(t, map[string]AnsibleHost{
		"web1.example.com": {
			"ansible_port": {Key: "ansible_port", Value: "2222", ValueType: "string"},
		},
		"web2.example.com": nil,
		"bastion.example.com": {
			"ansible_user": {Key: "ansible_user", Value: "admin", ValueType: "string"},
		},
	}, inv.Hosts)
}

func TestCreateInventoryHostRequest_WireFormat(t *testing.T) {
	testCases := map[string]struct {
		req        CreateInventoryHostRequest
		wantVars   string
		wantGroups string
	}{
		"Given nil vars and groups - then both are sent as null so the server keeps them": {
			req:        CreateInventoryHostRequest{HostAddress: "web1"},
			wantVars:   `null`,
			wantGroups: `null`,
		},
		"Given empty vars and groups - then both are sent as empty lists so the server clears them": {
			req:        CreateInventoryHostRequest{HostAddress: "web1", Vars: []AnsibleVariable{}, Groups: []string{}},
			wantVars:   `[]`,
			wantGroups: `[]`,
		},
		"Given vars and groups - then both are sent as given": {
			req: CreateInventoryHostRequest{
				HostAddress: "web1",
				Vars:        []AnsibleVariable{{Key: "ansible_port", Value: "2222", ValueType: "string"}},
				Groups:      []string{"web"},
			},
			wantVars:   `[{"key":"ansible_port","value":"2222","value_type":"string"}]`,
			wantGroups: `["web"]`,
		},
	}

	for desc, tc := range testCases {
		tc := tc
		t.Run(desc, func(t *testing.T) {
			var body []byte
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ = io.ReadAll(r.Body)
				w.WriteHeader(http.StatusCreated)
			}))
			t.Cleanup(server.Close)

			_, err := newTestClient(server.URL).AnsibleApi.AnsibleCreateInventoryHost(context.Background(), tc.req, "acc1", "org1", "proj1", "inv1")
			require.NoError(t, err)

			var got map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(body, &got))
			assert.JSONEq(t, tc.wantVars, string(got["vars"]))
			assert.JSONEq(t, tc.wantGroups, string(got["groups"]))
		})
	}
}
