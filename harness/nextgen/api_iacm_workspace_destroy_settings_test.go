/*
IaCM Workspace Destroy Settings — Unit Tests (TestIacmWorkspaceDestroySettings*)

No live Harness account required. A mock transport checks outgoing requests
and returns canned responses. Scope checks run without network access.

# Run all tests:
	go test -v -run '^TestIacmWorkspaceDestroySettings' \
	  -count=1 ./harness/nextgen/

# Run a single test:
	go test -v -run '^TestIacmWorkspaceDestroySettingsUpsertDates$' -count=1 ./harness/nextgen/

Tests:
	TestIacmWorkspaceDestroySettingsUpsertDelays
	  PUT sends separate destroy and workspace deletion delays with their respective units.

	TestIacmWorkspaceDestroySettingsUpsertDates
	  PUT sends explicit destroy and deletion dates and omits delays and the unset provisioner.

	TestIacmWorkspaceDestroySettingsUpsertRetainWorkspace
	  PUT sends delete_workspace=false and omits the workspace deletion schedule.

	TestIacmWorkspaceDestroySettingsGetWorkspace
	  GET returns the workspace TTL, pipeline, trigger, provisioner and deletion delay.

	TestIacmWorkspaceDestroySettingsGetInherited
	  GET preserves the project source and the inherited destroy and deletion dates.

	TestIacmWorkspaceDestroySettingsGetDisabled
	  GET omits an empty provisioner query parameter and reads the disabled state.

	TestIacmWorkspaceDestroySettingsDisable
	  DELETE sends the Terraform provisioner in the query and returns the disable status.

	TestIacmWorkspaceDestroySettingsEmptySuccess
	  PUT and DELETE accept empty or whitespace-only 200 responses and 204 responses.
	  GET preserves the HTTP response and reports a decoding error for missing settings.

	TestIacmWorkspaceDestroySettingsErrors
	  GET 404, PUT 400 and DELETE 403 preserve the HTTP status, error body and IaCM error model.
	  Malformed JSON on a successful GET returns a decoding error.

	TestIacmWorkspaceDestroySettingsScope
	  Missing scope identifiers and invalid workspace paths fail before the request reaches the transport.

	TestIacmWorkspaceDestroySettingsRequestScope
	  The live test guard accepts scoped GET, PUT and DELETE requests and rejects a different
	  account, organization, project or extra project query parameter.

	TestIacmWorkspaceDestroySettingsUpsertTimestamps
	  PUT decodes the optional destroy_at and delete_at timestamps alongside the status.
*/

package nextgen

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/harness/harness-go-sdk/harness/utils"
	"github.com/hashicorp/go-retryablehttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type destroySettingsTransport func(*http.Request) (*http.Response, error)

func (transport destroySettingsTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return transport(req)
}

func newDestroySettingsTestClient() *APIClient {
	client := retryablehttp.NewClient()
	client.RetryMax = 0
	client.Logger = nil
	return NewAPIClient(&Configuration{BasePath: "https://example.invalid/gateway", DefaultHeader: make(map[string]string), HTTPClient: client})
}

// Only allow the repository, workspace and TTL calls used by this test run.
type destroySettingsScope struct {
	account, org, project, id string
}

func (s destroySettingsScope) allows(req *http.Request) bool {
	base, err := url.Parse(utils.BaseUrl)
	if err != nil || req.URL.Scheme != base.Scheme || req.URL.Host != base.Host ||
		(req.Host != "" && req.Host != base.Host) || req.URL.User != nil || req.URL.EscapedPath() != req.URL.Path {
		return false
	}
	q, err := url.ParseQuery(req.URL.RawQuery)
	if err != nil {
		return false
	}
	repos := base.Path + "/code/api/v1/repos"
	if req.URL.Path == repos || req.URL.Path == repos+"/"+s.id {
		return ((req.Method == http.MethodPost && req.URL.Path == repos) ||
			(req.Method == http.MethodDelete && req.URL.Path == repos+"/"+s.id)) &&
			len(q) == 3 && len(q["accountIdentifier"]) == 1 && q.Get("accountIdentifier") == s.account &&
			len(q["orgIdentifier"]) == 1 && q.Get("orgIdentifier") == s.org &&
			len(q["projectIdentifier"]) == 1 && q.Get("projectIdentifier") == s.project
	}
	if len(req.Header.Values("Harness-Account")) != 1 || req.Header.Get("Harness-Account") != s.account {
		return false
	}
	workspaces := base.Path + "/iacm/api/orgs/" + s.org + "/projects/" + s.project + "/workspaces"
	workspace := workspaces + "/" + s.id
	switch req.URL.Path {
	case workspaces:
		return req.Method == http.MethodPost && len(q) == 0
	case workspace:
		return req.Method == http.MethodDelete && len(q) == 0
	case workspace + "/ephemeral-config":
		if req.Method == http.MethodPut {
			return len(q) == 0
		}
		return (req.Method == http.MethodGet || req.Method == http.MethodDelete) &&
			len(q) == 1 && len(q["provisioner"]) == 1 && q.Get("provisioner") == "terraform"
	default:
		return false
	}
}

// Exercise the real SDK request encoder and decoder without a network connection.
func destroySettingsTestAPI(t *testing.T, method, query, payload string, status int, response string) *WorkspacesApiService {
	t.Helper()
	client := newDestroySettingsTestClient()
	calls := 0
	t.Cleanup(func() { assert.Equal(t, 1, calls) })
	client.cfg.HTTPClient.HTTPClient.Transport = destroySettingsTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		assert.Equal(t, method, r.Method)
		assert.Equal(t, "/gateway/iacm/api/orgs/org/projects/proj/workspaces/ws/ephemeral-config", r.URL.Path)
		assert.Equal(t, query, r.URL.RawQuery)
		assert.Equal(t, "acct", r.Header.Get("Harness-Account"))
		assert.Equal(t, "application/json", r.Header.Get("Accept"))
		assert.Equal(t, "test-key", r.Header.Get("x-api-key"))
		if payload == "" {
			assert.Empty(t, r.Header.Get("Content-Type"))
			if r.Body != nil {
				defer r.Body.Close()
				data, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				assert.Empty(t, data)
			}
		} else {
			assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
			require.NotNil(t, r.Body)
			defer r.Body.Close()
			data, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			assert.JSONEq(t, payload, string(data))
		}
		header := make(http.Header)
		if status != http.StatusNoContent {
			header.Set("Content-Type", "application/json")
		}
		return &http.Response{StatusCode: status, Status: http.StatusText(status), Header: header, Body: io.NopCloser(strings.NewReader(response))}, nil
	})
	return client.WorkspaceApi
}

func destroySettingsTestContext(t *testing.T) context.Context {
	return context.WithValue(t.Context(), ContextAPIKey, APIKey{Key: "test-key"})
}

// Delay-based settings use destroy_delay_* on write and ttl_* on read.
func TestIacmWorkspaceDestroySettingsUpsertDelays(t *testing.T) {
	checkDestroySettingsUpsert(t, IacmWorkspaceDestroySettingsRequest{
		PipelineId: "destroy", Provisioner: "terraform", DestroyDelayValue: 30, DestroyDelayUnit: "days",
		DeleteWorkspace: true, DeleteDelayValue: 2, DeleteDelayUnit: "hours",
	}, `{
 "pipeline_id":"destroy","provisioner":"terraform","destroy_delay_value":30,"destroy_delay_unit":"days",
 "delete_workspace":true,"delete_delay_value":2,"delete_delay_unit":"hours"
 }`)
}

// Explicit dates must omit delay fields and an unspecified provisioner.
func TestIacmWorkspaceDestroySettingsUpsertDates(t *testing.T) {
	checkDestroySettingsUpsert(t, IacmWorkspaceDestroySettingsRequest{
		PipelineId: "destroy", DestroyOnDate: "2030-01-01", DeleteWorkspace: true, DeleteOnDate: "2030-01-03",
	}, `{"pipeline_id":"destroy","destroy_on_date":"2030-01-01","delete_workspace":true,"delete_on_date":"2030-01-03"}`)
}

// Explicit false clears an earlier workspace deletion schedule.
func TestIacmWorkspaceDestroySettingsUpsertRetainWorkspace(t *testing.T) {
	checkDestroySettingsUpsert(t, IacmWorkspaceDestroySettingsRequest{
		PipelineId: "destroy", Provisioner: "opentofu", DestroyDelayValue: 12, DestroyDelayUnit: "hours",
	}, `{"pipeline_id":"destroy","provisioner":"opentofu","destroy_delay_value":12,"destroy_delay_unit":"hours","delete_workspace":false}`)
}

func checkDestroySettingsUpsert(t *testing.T, body IacmWorkspaceDestroySettingsRequest, want string) {
	t.Helper()
	api := destroySettingsTestAPI(t, http.MethodPut, "", want, http.StatusOK, `{"status":"ephemeral automation enabled"}`)
	got, resp, err := api.UpsertIacmWorkspaceDestroySettings(destroySettingsTestContext(t), "acct", "org", "proj", "ws", body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, IacmWorkspaceDestroySettingsResult{Status: "ephemeral automation enabled"}, got)
}

func TestIacmWorkspaceDestroySettingsGetWorkspace(t *testing.T) {
	checkDestroySettingsGet(t, "terraform", "provisioner=terraform", `{
 "enabled":true,"pipeline_id":"destroy","source":"workspace","trigger_id":"id","provisioner":"terraform",
 "ttl_value":30,"ttl_unit":"days","destroy_at":"30 days TTL","delete_workspace":true,
 "delete_delay_value":2,"delete_delay_unit":"days"
 }`, IacmWorkspaceDestroySettingsResponse{
		Enabled: true, PipelineId: "destroy", Source: "workspace", TriggerId: "id", Provisioner: "terraform",
		TTLValue: 30, TTLUnit: "days", DestroyAt: "30 days TTL", DeleteWorkspace: true, DeleteDelayValue: 2, DeleteDelayUnit: "days",
	})
}

func TestIacmWorkspaceDestroySettingsGetInherited(t *testing.T) {
	checkDestroySettingsGet(t, "opentofu", "provisioner=opentofu", `{
 "enabled":true,"source":"project","destroy_on_date":"2030-01-01",
 "delete_workspace":true,"delete_on_date":"2030-01-03","delete_at":"2030-01-03T00:00:00Z"
 }`, IacmWorkspaceDestroySettingsResponse{
		Enabled: true, Source: "project", DestroyOnDate: "2030-01-01", DeleteWorkspace: true,
		DeleteOnDate: "2030-01-03", DeleteAt: "2030-01-03T00:00:00Z",
	})
}

func TestIacmWorkspaceDestroySettingsGetDisabled(t *testing.T) {
	checkDestroySettingsGet(t, "", "", `{"enabled":false,"source":"disabled"}`, IacmWorkspaceDestroySettingsResponse{Source: "disabled"})
}

func checkDestroySettingsGet(t *testing.T, provisioner, query, response string, want IacmWorkspaceDestroySettingsResponse) {
	t.Helper()
	api := destroySettingsTestAPI(t, http.MethodGet, query, "", http.StatusOK, response)
	got, _, err := api.GetIacmWorkspaceDestroySettings(destroySettingsTestContext(t), "acct", "org", "proj", "ws", provisioner)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestIacmWorkspaceDestroySettingsDisable(t *testing.T) {
	api := destroySettingsTestAPI(t, "DELETE", "provisioner=terraform", "", 200, `{"status":"ephemeral automation disabled"}`)
	got, _, err := api.DisableIacmWorkspaceDestroySettings(destroySettingsTestContext(t), "acct", "org", "proj", "ws", "terraform")
	require.NoError(t, err)
	assert.Equal(t, "ephemeral automation disabled", got.Status)
}

func TestIacmWorkspaceDestroySettingsEmptySuccess(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"empty", http.StatusOK, ""},
		{"whitespace", http.StatusOK, " \t\r\n"},
		{"no content", http.StatusNoContent, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := destroySettingsTestContext(t)
			const payload = `{"pipeline_id":"destroy","delete_workspace":false}`
			api := destroySettingsTestAPI(t, http.MethodPut, "", payload, tc.status, tc.body)
			got, resp, err := api.UpsertIacmWorkspaceDestroySettings(ctx, "acct", "org", "proj", "ws", IacmWorkspaceDestroySettingsRequest{PipelineId: "destroy"})
			require.NoError(t, err)
			require.NotNil(t, resp)
			assert.Equal(t, tc.status, resp.StatusCode)
			assert.Equal(t, IacmWorkspaceDestroySettingsResult{}, got)

			api = destroySettingsTestAPI(t, http.MethodDelete, "", "", tc.status, tc.body)
			got, resp, err = api.DisableIacmWorkspaceDestroySettings(ctx, "acct", "org", "proj", "ws", "")
			require.NoError(t, err)
			require.NotNil(t, resp)
			assert.Equal(t, tc.status, resp.StatusCode)
			assert.Equal(t, IacmWorkspaceDestroySettingsResult{}, got)

			api = destroySettingsTestAPI(t, http.MethodGet, "", "", tc.status, tc.body)
			_, resp, err = api.GetIacmWorkspaceDestroySettings(ctx, "acct", "org", "proj", "ws", "")
			require.NotNil(t, resp)
			assert.Equal(t, tc.status, resp.StatusCode)
			require.ErrorContains(t, err, "decode workspace destroy settings:")
			var apiErr GenericSwaggerError
			assert.NotErrorAs(t, err, &apiErr)
		})
	}
}

func TestIacmWorkspaceDestroySettingsErrors(t *testing.T) {
	for _, tc := range []struct {
		method string
		status int
	}{
		{"GET", 404}, {"PUT", 400}, {"DELETE", 403},
	} {
		t.Run(tc.method, func(t *testing.T) {
			const msg = `{"name":"IaCMError","message":"request rejected"}`
			payload := ""
			if tc.method == "PUT" {
				payload = `{"pipeline_id":"destroy","delete_workspace":false}`
			}
			api := destroySettingsTestAPI(t, tc.method, "", payload, tc.status, msg)
			ctx := destroySettingsTestContext(t)
			var resp *http.Response
			var err error
			switch tc.method {
			case "GET":
				_, resp, err = api.GetIacmWorkspaceDestroySettings(ctx, "acct", "org", "proj", "ws", "")
			case "PUT":
				_, resp, err = api.UpsertIacmWorkspaceDestroySettings(ctx, "acct", "org", "proj", "ws", IacmWorkspaceDestroySettingsRequest{PipelineId: "destroy"})
			case "DELETE":
				_, resp, err = api.DisableIacmWorkspaceDestroySettings(ctx, "acct", "org", "proj", "ws", "")
			}
			var apiErr GenericSwaggerError
			require.ErrorAs(t, err, &apiErr)
			require.NotNil(t, resp)
			assert.Equal(t, tc.status, resp.StatusCode)
			assert.JSONEq(t, msg, string(apiErr.Body()))
			assert.Equal(t, IacmError{Name: "IaCMError", Message: "request rejected"}, apiErr.Model())
		})
	}
	t.Run("invalid JSON", func(t *testing.T) {
		api := destroySettingsTestAPI(t, "GET", "", "", 200, "{")
		_, resp, err := api.GetIacmWorkspaceDestroySettings(destroySettingsTestContext(t), "acct", "org", "proj", "ws", "")
		require.Error(t, err)
		require.NotNil(t, resp)
	})
}

func TestIacmWorkspaceDestroySettingsScope(t *testing.T) {
	client := newDestroySettingsTestClient()
	client.cfg.HTTPClient.HTTPClient.Transport = destroySettingsTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid scope reached transport")
		return nil, nil
	})
	for _, tc := range []struct{ name, account, org, project, workspace string }{
		{"missing account", "", "org", "proj", "ws"},
		{"missing org", "acct", "", "proj", "ws"},
		{"missing project", "acct", "org", "", "ws"},
		{"missing workspace", "acct", "org", "proj", ""},
		{"parent path", "acct", "org", "proj", ".."},
		{"path traversal", "acct", "org", "proj", "../ws"},
		{"nested path", "acct", "org", "proj", "a/b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, resp, err := client.WorkspaceApi.DisableIacmWorkspaceDestroySettings(t.Context(), tc.account, tc.org, tc.project, tc.workspace, "terraform")
			require.Error(t, err)
			require.Nil(t, resp)
		})
	}
}

// Verify the guarded transport used by the live suite accepts only the selected
// account and project for this workspace endpoint. No HTTP request is sent.
func TestIacmWorkspaceDestroySettingsRequestScope(t *testing.T) {
	scope := destroySettingsScope{account: "acct", org: "org", project: "proj", id: "ws"}
	const repoQuery = "?accountIdentifier=acct&orgIdentifier=org&projectIdentifier=proj"
	const repos = "/code/api/v1/repos"
	const workspaces = "/iacm/api/orgs/org/projects/proj/workspaces"
	const endpoint = "/iacm/api/orgs/org/projects/proj/workspaces/ws/ephemeral-config"
	for _, tc := range []struct {
		name, method, account, path string
		allowed                     bool
	}{
		{"read", "GET", "acct", endpoint + "?provisioner=terraform", true},
		{"update", "PUT", "acct", endpoint, true},
		{"disable", "DELETE", "acct", endpoint + "?provisioner=terraform", true},
		{"create repository", "POST", "", repos + repoQuery, true},
		{"delete repository", "DELETE", "", repos + "/ws" + repoQuery, true},
		{"another repository", "DELETE", "", repos + "/other" + repoQuery, false},
		{"wrong repository scope", "POST", "", repos + repoQuery + "&orgIdentifier=other", false},
		{"create workspace", "POST", "acct", workspaces, true},
		{"delete workspace", "DELETE", "acct", workspaces + "/ws", true},
		{"another workspace", "DELETE", "acct", workspaces + "/other", false},
		{"other endpoint", "PUT", "acct", workspaces + "/ws/drift-config", false},
		{"wrong account", "PUT", "other", endpoint, false},
		{"wrong project", "PUT", "acct", strings.Replace(endpoint, "/proj/", "/other/", 1), false},
		{"wrong org", "PUT", "acct", strings.Replace(endpoint, "/org/", "/other/", 1), false},
		{"extra project query", "DELETE", "acct", endpoint + "?projectIdentifier=other", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(tc.method, utils.BaseUrl+tc.path, nil)
			require.NoError(t, err)
			req.Header.Set("Harness-Account", tc.account)
			assert.Equal(t, tc.allowed, scope.allows(req))
		})
	}
}

// The backend may report computed timestamps along with the PUT status.
func TestIacmWorkspaceDestroySettingsUpsertTimestamps(t *testing.T) {
	api := destroySettingsTestAPI(t, "PUT", "", `{"pipeline_id":"destroy","destroy_on_date":"2030-01-01","delete_workspace":true,"delete_on_date":"2030-01-03"}`, 200,
		`{"status":"enabled","destroy_at":"2030-01-01T00:00:00Z","delete_at":"2030-01-03T00:00:00Z"}`)
	got, _, err := api.UpsertIacmWorkspaceDestroySettings(destroySettingsTestContext(t), "acct", "org", "proj", "ws", IacmWorkspaceDestroySettingsRequest{
		PipelineId: "destroy", DestroyOnDate: "2030-01-01", DeleteWorkspace: true, DeleteOnDate: "2030-01-03",
	})
	require.NoError(t, err)
	assert.Equal(t, IacmWorkspaceDestroySettingsResult{Status: "enabled", DestroyAt: "2030-01-01T00:00:00Z", DeleteAt: "2030-01-03T00:00:00Z"}, got)
}
