/*
IaCM Workspace Filters — Unit Tests (TestIacmWorkspaceFilters*, TestIacmFilterRequest*)

No live Harness account required. All HTTP calls are intercepted by a roundTripperFunc
that asserts the outgoing request and returns a canned response.

# Run all tests:
	go test -v -run '^TestIacmWorkspaceFilters|^TestIacmFilterRequest|^TestIacmFilterJournal|^TestIacmFilterVariable' \
	  -count=1 ./harness/nextgen/

# Run a single test:
	go test -v -run '^TestIacmWorkspaceFiltersRepeatBareKeys$' -count=1 ./harness/nextgen/

Tests:
	TestIacmWorkspaceFiltersRepeatBareKeys
	  Bare-key tags (tagsOnly) are sent as repeated ?tags= params without colon encoding.

	TestIacmWorkspaceFiltersRetainMultipleValuesForSameKey
	  Multiple key:value pairs for the same key are preserved as separate ?tags= params.

	TestIacmWorkspaceFiltersPreserveReservedCharactersAndCase
	  Tag strings containing +, &, / and mixed case are sent unchanged (not percent-encoded).

	TestIacmWorkspaceFiltersPreserveDuplicateTags
	  Duplicate tag entries are forwarded as-is; deduplication is the server's responsibility.

	TestIacmWorkspaceFiltersRepeatStatuses
	  Multiple statuses are sent as repeated ?status= params.

	TestIacmWorkspaceFiltersCombineKeysValuesAndStatuses
	  tagsOnly + valuedTags + statuses are all merged into the correct query params.

	TestIacmWorkspaceFiltersOmitEmptySlices
	  Empty tagsOnly and statuses slices produce no query params.

	TestIacmWorkspaceFiltersSearchWithoutFilters
	  Zero-value iacmParamsCombination sends only the fixed searchTerm/page/limit/sort params.

	TestIacmFilterRequestScope
	  filterTransport allows only requests that match the run's account, org and project.
	  Verifies workspace, variable, secret, pipeline, repository paths and rejects
	  cross-project, cross-org, wrong-account, path-traversal and unknown endpoints.

	TestIacmFilterJournal
	  openJournal creates a 0600 JSONL file; record and deleted write structured entries.

	TestIacmFilterVariableLookup
	  variable() returns nil for 404/known-missing-400, errors for unexpected responses.

	TestIacmFilterVariableCleanup
	  deleteAndVerifyVariable issues DELETE then GET to confirm removal; errors on
	  still-present, denied verification or failed delete.
*/

package nextgen

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/antihax/optional"
	"github.com/harness/harness-go-sdk/harness/utils"
	"github.com/hashicorp/go-retryablehttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type iacmParamsCombination struct {
	tagsOnly   []string
	valuedTags []string
	statuses   []string
}

func (p iacmParamsCombination) options() *WorkspacesApiWorkspacesListWorkspacesOpts {
	opts := &WorkspacesApiWorkspacesListWorkspacesOpts{}
	if p.tagsOnly != nil || p.valuedTags != nil {
		tags := append([]string{}, p.tagsOnly...)
		opts.Tags = optional.NewInterface(append(tags, p.valuedTags...))
	}
	if p.statuses != nil {
		opts.Status = optional.NewInterface(p.statuses)
	}
	return opts
}

func TestIacmWorkspaceFiltersRepeatBareKeys(t *testing.T) {
	checkWorkspaceFilters(t,
		iacmParamsCombination{tagsOnly: []string{"env", "team"}},
		url.Values{"tags": {"env", "team"}},
	)
}

func TestIacmWorkspaceFiltersRetainMultipleValuesForSameKey(t *testing.T) {
	checkWorkspaceFilters(t,
		iacmParamsCombination{valuedTags: []string{"env:prod", "env:dev"}},
		url.Values{"tags": {"env:prod", "env:dev"}},
	)
}

func TestIacmWorkspaceFiltersPreserveReservedCharactersAndCase(t *testing.T) {
	checkWorkspaceFilters(t,
		iacmParamsCombination{valuedTags: []string{"Team:A+B & C/ops:1"}},
		url.Values{"tags": {"Team:A+B & C/ops:1"}},
	)
}

func TestIacmWorkspaceFiltersPreserveDuplicateTags(t *testing.T) {
	checkWorkspaceFilters(t,
		iacmParamsCombination{tagsOnly: []string{"env", "env"}},
		url.Values{"tags": {"env", "env"}},
	)
}

func TestIacmWorkspaceFiltersRepeatStatuses(t *testing.T) {
	checkWorkspaceFilters(t,
		iacmParamsCombination{statuses: []string{"failed", "apply_needed", "rollback_applied", "unknown"}},
		url.Values{"status": {"failed", "apply_needed", "rollback_applied", "unknown"}},
	)
}

func TestIacmWorkspaceFiltersCombineKeysValuesAndStatuses(t *testing.T) {
	checkWorkspaceFilters(t,
		iacmParamsCombination{
			tagsOnly:   []string{"team"},
			valuedTags: []string{"env:prod"},
			statuses:   []string{"active", "drifted"},
		},
		url.Values{
			"tags":   {"team", "env:prod"},
			"status": {"active", "drifted"},
		},
	)
}

func TestIacmWorkspaceFiltersOmitEmptySlices(t *testing.T) {
	checkWorkspaceFilters(t,
		iacmParamsCombination{tagsOnly: []string{}, statuses: []string{}},
		url.Values{},
	)
}

func TestIacmWorkspaceFiltersSearchWithoutFilters(t *testing.T) {
	checkWorkspaceFilters(t, iacmParamsCombination{}, url.Values{})
}

// Exercise the SDK encoder and decoder without a Harness account.
func checkWorkspaceFilters(t *testing.T, params iacmParamsCombination, want url.Values) {
	t.Helper()
	opts := params.options()
	opts.SearchTerm = optional.NewString("test run")
	opts.Page = optional.NewInt32(2)
	opts.Limit = optional.NewInt32(3)
	opts.Sort = optional.NewString("name,DESC")
	want.Set("searchTerm", "test run")
	want.Set("page", "2")
	want.Set("limit", "3")
	want.Set("sort", "name,DESC")

	client := newTestClient("https://example.invalid")
	client.cfg.HTTPClient.HTTPClient.Transport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/iacm/api/orgs/org/projects/project/workspaces", req.URL.Path)
		assert.Equal(t, "account", req.Header.Get("Harness-Account"))
		assert.Equal(t, want, req.URL.Query())
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`[
 {"identifier":"a","status":"active","tags":{"env":"prod","team":"abc"}},
 {"identifier":"b","status":"inactive","tags":{}},
 {"identifier":"c","status":"drifted"}
 ]`))}, nil
	})
	rows, _, err := client.WorkspaceApi.WorkspacesListWorkspaces(t.Context(), "org", "project", "account", opts)
	require.NoError(t, err)
	require.Len(t, rows, 3)
	assert.Equal(t, map[string]string{"env": "prod", "team": "abc"}, rows[0].Tags)
	assert.Equal(t, map[string]string{}, rows[1].Tags)
	assert.Nil(t, rows[2].Tags)
	assert.Equal(t, "drifted", rows[2].Status)
}

func TestIacmFilterRequestScope(t *testing.T) {
	t.Setenv("HARNESS_ACCOUNT_ID", "acct")
	t.Setenv(filterOrgEnv, "org_2")
	t.Setenv(filterProjectEnv, "project_3")
	scope, err := filterScopeFromEnv()
	require.NoError(t, err)
	const query = "?accountIdentifier=acct&orgIdentifier=org_2&projectIdentifier=project_3"
	const ws = "/iacm/api/orgs/org_2/projects/project_3/workspaces"
	const body = `{"variable":{"orgIdentifier":"org_2","projectIdentifier":"project_3"}}`
	for _, tc := range []struct {
		name, method, uri, payload string
		allowed                    bool
	}{
		{"workspace", "GET", ws, "", true},
		{"workspace cleanup", "DELETE", ws + "/test", "", true},
		{"other project", "DELETE", strings.Replace(ws, "project_3", "other", 1) + "/test", "", false},
		{"missing scope", "GET", "/ng/api/variables/id?accountIdentifier=acct", "", false},
		{"wrong account", "GET", "/ng/api/variables/id" + strings.Replace(query, "acct", "different", 1), "", false},
		{"other org", "DELETE", "/code/api/v1/repos/id" + strings.Replace(query, "org_2", "other", 1), "", false},
		{"duplicate scope", "DELETE", "/code/api/v1/repos/id" + query + "&projectIdentifier=other", "", false},
		{"repository", "POST", "/code/api/v1/repos" + query, "{}", true},
		{"variable", "PUT", "/ng/api/variables?accountIdentifier=acct", body, true},
		{"wrong variable scope", "PUT", "/ng/api/variables?accountIdentifier=acct", strings.Replace(body, "org_2", "other", 1), false},
		{"unscoped secret", "POST", "/ng/api/v2/secrets" + query, "{}", false},
		{"unscoped pipeline", "POST", "/pipeline/api/pipelines/v2" + query, "{}", false},
		{"traversal", "DELETE", ws + "/../other", "", false},
		{"unknown endpoint", "POST", "/ng/api/organizations" + query, "{}", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sent := false
			g := filterTransport{scope, roundTripperFunc(func(r *http.Request) (*http.Response, error) {
				sent = true
				data, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				require.Equal(t, tc.payload, string(data))
				return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
			})}
			req, err := http.NewRequest(tc.method, utils.BaseUrl+tc.uri, strings.NewReader(tc.payload))
			require.NoError(t, err)
			req.Header.Set("Harness-Account", "acct")
			_, err = g.RoundTrip(req)
			require.Equal(t, tc.allowed, sent)
			require.Equal(t, tc.allowed, err == nil)
		})
	}
	for _, key := range []string{filterOrgEnv, filterProjectEnv, "HARNESS_ACCOUNT_ID"} {
		t.Run(key, func(t *testing.T) {
			g := filterTransport{scope, roundTripperFunc(func(*http.Request) (*http.Response, error) {
				t.Fatal("request sent after scope change")
				return nil, nil
			})}
			for _, value := range []string{"", "  ", "../escape", "changed"} {
				t.Setenv(key, value)
				req, err := http.NewRequest("DELETE", utils.BaseUrl+ws+"/test", nil)
				require.NoError(t, err)
				req.Header.Set("Harness-Account", "acct")
				_, err = g.RoundTrip(req)
				require.Error(t, err)
			}
		})
	}
}

func TestIacmFilterJournal(t *testing.T) {
	scope := filterScope{account: "test", org: "exampleOrg", project: "exampleProject"}
	dir := t.TempDir()
	for _, prefix := range []string{"hsf177rsrcabcdef1234", "hsf177rsrc1234abcdef"} {
		t.Run(prefix, func(t *testing.T) {
			f := workspaceFilterFixture{prefix: prefix, filterScope: scope}
			f.openJournal(t, dir)
			f.record(t, "created", "workspace", prefix+"a")
			f.deleted(t, "workspace", prefix+"a", nil)
		})
	}
	files, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, files, 2)
	for _, file := range files {
		info, err := file.Info()
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0600), info.Mode().Perm())
		data, err := os.ReadFile(filepath.Join(dir, file.Name()))
		require.NoError(t, err)
		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		require.Len(t, lines, 3)
		for i, event := range []string{"created", "deleted", "passed"} {
			var entry map[string]string
			require.NoError(t, json.Unmarshal([]byte(lines[i]), &entry))
			require.Equal(t, event, entry["event"])
			require.True(t, strings.HasPrefix(file.Name(), entry["run"]))
			require.Equal(t, scope.org, entry["org"])
			require.Equal(t, scope.project, entry["project"])
		}
	}
}

func TestIacmFilterVariableLookup(t *testing.T) {
	const id = "fixtureavar"
	const missing = `{"message":"Variable with identifier [fixtureavar] in project [testProject] and org [testOrg] not found"}`
	for _, tc := range []struct {
		name      string
		status    int
		body      string
		wantError bool
	}{
		{"missing404", 404, `{}`, false},
		{"missing400", 400, missing, false},

		{"otherVariable", 400, strings.Replace(missing, id, "other", 1), true},
		{"otherProject", 400, strings.Replace(missing, "testProject", "other", 1), true},
		{"otherOrg", 400, strings.Replace(missing, "testOrg", "other", 1), true},
		{"permissionDenied", 403, missing, true},
		{"backendFailure", 500, `{"message":"database unavailable"}`, true},
		{"invalidRequest", 400, `{"message":"project not found"}`, true},
		{"unowned", 200, `{"data":{"variable":{"identifier":"fixtureavar","orgIdentifier":"testOrg","projectIdentifier":"testProject","description":"other"}}}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := newTestClient("https://example.invalid")
			client.cfg.HTTPClient.HTTPClient.Transport = roundTripperFunc(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Status: http.StatusText(tc.status), Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			f := workspaceFilterFixture{client: client, prefix: "fixture", filterScope: filterScope{account: "testAccount", org: "testOrg", project: "testProject"}}
			v, err := f.variable(t.Context(), id)
			require.Nil(t, v)
			if tc.wantError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestIacmFilterVariableCleanup(t *testing.T) {
	const missing = `{"message":"Variable with identifier [fixtureavar] in project [testProject] and org [testOrg] not found"}`
	const present = `{"data":{"variable":{"identifier":"fixtureavar","orgIdentifier":"testOrg","projectIdentifier":"testProject","description":"fixture"}}}`
	for _, tc := range []struct {
		name         string
		deleteStatus int
		deleteBody   string
		getStatus    int
		getBody      string
		wantError    bool
	}{
		{"missing acknowledgement", 200, `{"status":"SUCCESS"}`, 400, missing, false},
		{"empty body", 204, "", 404, "", false},
		{"false acknowledgement", 200, `{"data":false}`, 400, missing, false},
		{"still exists", 200, `{"data":true}`, 200, present, true},
		{"verification denied", 200, `{"data":true}`, 403, "{}", true},
		{"delete denied", 403, "{}", 0, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := newTestClient("https://example.invalid")
			calls := []string{}
			client.cfg.HTTPClient.HTTPClient.Transport = roundTripperFunc(func(r *http.Request) (*http.Response, error) {
				calls = append(calls, r.Method)
				require.Equal(t, "/ng/api/variables/fixtureavar", r.URL.Path)
				require.Equal(t, "testOrg", r.URL.Query().Get("orgIdentifier"))
				require.Equal(t, "testProject", r.URL.Query().Get("projectIdentifier"))
				status, body := tc.deleteStatus, tc.deleteBody
				if r.Method == http.MethodGet {
					status, body = tc.getStatus, tc.getBody
				}
				return &http.Response{StatusCode: status, Status: http.StatusText(status), Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
			})
			f := workspaceFilterFixture{client: client, prefix: "fixture", filterScope: filterScope{account: "testAccount", org: "testOrg", project: "testProject"}}
			err := f.deleteAndVerifyVariable(t.Context(), "fixtureavar")
			if tc.wantError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			want := []string{http.MethodDelete}
			if tc.getStatus != 0 {
				want = append(want, http.MethodGet)
			}
			require.Equal(t, want, calls)
		})
	}
}

// Shared helpers used by the offline tests and the tagged acceptance suite.
const (
	filterOrgEnv     = "HARNESS_IACM_TEST_ORG_ID"
	filterProjectEnv = "HARNESS_IACM_TEST_PROJECT_ID"
)

type filterScope struct{ account, org, project string }

// These IDs appear both in URL paths and in generated Terraform configuration.
var filterID = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func filterScopeFromEnv() (filterScope, error) {
	s := filterScope{account: os.Getenv("HARNESS_ACCOUNT_ID"), org: os.Getenv(filterOrgEnv), project: os.Getenv(filterProjectEnv)}
	if !filterID.MatchString(s.org) || !filterID.MatchString(s.project) {
		return filterScope{}, fmt.Errorf("%s and %s are required and must be valid identifiers", filterOrgEnv, filterProjectEnv)
	}
	if !filterID.MatchString(s.account) {
		return filterScope{}, fmt.Errorf("HARNESS_ACCOUNT_ID is required and must be a valid identifier")
	}
	return s, nil
}

// Both NextGen and Harness Code use the same boundary, including during cleanup.
// Do not use the SDK debug transport here: one POST contains the inline key.
func (s filterScope) configureHTTP(c *retryablehttp.Client) {
	c.RetryMax = 0
	c.Logger = nil
	c.HTTPClient = &http.Client{
		Timeout:       45 * time.Second,
		Transport:     filterTransport{s, http.DefaultTransport},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

type filterTransport struct {
	scope filterScope
	next  http.RoundTripper
}

func (g filterTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	current, err := filterScopeFromEnv()
	if err == nil && current == g.scope && g.scope.allows(r) {
		return g.next.RoundTrip(r)
	}
	if r.Body != nil {
		_ = r.Body.Close()
	}
	if err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("blocked IACM test request: scope changed or request does not match the run's account, organization and project")
}

func (s filterScope) allows(r *http.Request) bool {
	base, _ := url.Parse(utils.BaseUrl)
	p, ok := strings.CutPrefix(r.URL.Path, base.Path+"/")
	if !ok || r.URL.Scheme != base.Scheme || r.URL.Host != base.Host || r.Host != "" && r.Host != base.Host ||
		r.URL.User != nil || path.Clean(p) != p || r.URL.EscapedPath() != r.URL.Path {
		return false
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return false
	}
	matches := func(k, want string) bool { return len(q[k]) == 1 && q.Get(k) == want }
	// IACM uses the account header and embeds the scope in the URL.
	ws := "iacm/api/orgs/" + s.org + "/projects/" + s.project + "/workspaces"
	if p == ws || strings.HasPrefix(p, ws+"/") {
		return len(r.Header.Values("Harness-Account")) == 1 && r.Header.Get("Harness-Account") == s.account &&
			!q.Has("accountIdentifier") && !q.Has("orgIdentifier") && !q.Has("projectIdentifier")
	}
	if !matches("accountIdentifier", s.account) {
		return false
	}
	// UpdateVariable is the only request with scope exclusively in the JSON body.
	if r.Method == http.MethodPut && p == "ng/api/variables" {
		return !q.Has("orgIdentifier") && !q.Has("projectIdentifier") && s.matchesBody(r, "variable")
	}
	if !matches("orgIdentifier", s.org) || !matches("projectIdentifier", s.project) {
		return false
	}
	switch {
	case r.Method == http.MethodPost && p == "ng/api/v2/secrets":
		return s.matchesBody(r, "secret")
	case r.Method == http.MethodPost && p == "pipeline/api/pipelines/v2":
		return s.matchesBody(r, "pipeline")
	case p == "code/api/v1/repos", strings.HasPrefix(p, "code/api/v1/repos/"),
		strings.HasPrefix(p, "pipeline/api/pipelines/"), strings.HasPrefix(p, "pipeline/api/pipeline/execute/"),
		strings.HasPrefix(p, "ng/api/v2/secrets/"), strings.HasPrefix(p, "ng/api/variables/"):
		return true
	default:
		return false
	}
}

// Inspect a copy so the SDK can still send the original body unchanged.
func (s filterScope) matchesBody(r *http.Request, field string) bool {
	if r.GetBody == nil {
		return false
	}
	body, err := r.GetBody()
	if err != nil {
		return false
	}
	defer body.Close()
	data, err := io.ReadAll(body)
	var payload map[string]struct {
		Org     string `json:"orgIdentifier"`
		Project string `json:"projectIdentifier"`
	}
	return err == nil && json.Unmarshal(data, &payload) == nil && payload[field].Org == s.org && payload[field].Project == s.project
}

type workspaceFilterFixture struct {
	client *APIClient
	filterScope
	prefix        string
	commit        string
	secretCreated bool
	checkFailed   bool
	journal       *os.File
}

func (f *workspaceFilterFixture) openJournal(t *testing.T, dir string) {
	t.Helper()
	if dir == "" {
		return
	}
	now := time.Now()
	dir = strings.ReplaceAll(dir, "<MM-dd-hh-mm-ss>", now.Format("01-02-15-04-05"))
	require.NoError(t, os.MkdirAll(dir, 0700))
	path := filepath.Join(dir, f.prefix+"-"+now.Format("01-02-15-04-05")+".jsonl")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	require.NoError(t, err)
	f.journal = file
	t.Logf("IACM resource journal: %s", path)
	t.Cleanup(func() {
		outcome := "passed"
		if t.Failed() || f.checkFailed {
			outcome = "failed"
		}
		f.record(t, outcome, "run", f.prefix)
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	})
}

// Persist intent before each create so interrupted runs can be reconciled.
// Never record headers, request bodies, response bodies or raw errors.
func (f *workspaceFilterFixture) record(t *testing.T, event, kind, id string) {
	t.Helper()
	t.Logf("%s/%s %s %s %s", f.org, f.project, event, kind, id)
	if f.journal == nil {
		return
	}
	err := json.NewEncoder(f.journal).Encode(map[string]string{
		"time": time.Now().Format(time.RFC3339Nano), "run": f.prefix, "account": f.account,
		"org": f.org, "project": f.project, "event": event, "kind": kind, "id": id,
	})
	if err == nil {
		err = f.journal.Sync()
	}
	if err != nil {
		t.Errorf("resource journal write failed: %v", err)
		// Never start a new resource if its identity could not be recorded.
		if event == "creating" || event == "planned" || event == "started" {
			t.FailNow()
		}
	}
}

func (f *workspaceFilterFixture) deleted(t *testing.T, kind, id string, err error) {
	t.Helper()
	if err != nil {
		f.record(t, "cleanup_failed", kind, id)
		t.Errorf("could not delete %s %s (%T)", kind, id, err)
		return
	}
	f.record(t, "deleted", kind, id)
}

func (f *workspaceFilterFixture) variable(ctx context.Context, id string) (*VariableDto, error) {
	result, resp, err := f.client.VariablesApi.GetVariable(ctx, id, f.account, &VariablesApiGetVariableOpts{
		OrgIdentifier: optional.NewString(f.org), ProjectIdentifier: optional.NewString(f.project),
	})
	if resp != nil {
		switch resp.StatusCode {
		case http.StatusNotFound:
			return nil, nil
		case http.StatusBadRequest:
			// Harness can report a missing variable as a validation error.
			// Only accept the exact lookup miss for this ID and scope.
			missing := fmt.Sprintf("Variable with identifier [%s] in project [%s] and org [%s] not found", id, f.project, f.org)
			if err != nil && err.Error() == missing {
				return nil, nil
			}
		}
	}
	if err != nil {
		return nil, err
	}
	if result.Data == nil || result.Data.Variable == nil {
		return nil, fmt.Errorf("missing variable response for %s", id)
	}
	v := result.Data.Variable
	if v.Identifier != id || v.OrgIdentifier != f.org || v.ProjectIdentifier != f.project || v.Description != f.prefix || !strings.HasPrefix(id, f.prefix) {
		return nil, fmt.Errorf("refusing to touch variable %s outside this run", id)
	}
	return v, nil
}

// A successful DELETE can omit data or the entire response body. Check the
// scoped resource itself, even when the SDK decoded a true acknowledgement.
func (f *workspaceFilterFixture) deleteAndVerifyVariable(ctx context.Context, id string) error {
	_, resp, err := f.client.VariablesApi.DeleteVariable(ctx, f.account, id, &VariablesApiDeleteVariableOpts{
		OrgIdentifier: optional.NewString(f.org), ProjectIdentifier: optional.NewString(f.project),
	})
	if resp == nil {
		return fmt.Errorf("DELETE returned no response (%T)", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("DELETE returned HTTP %d", resp.StatusCode)
	}
	remaining, lookupErr := f.variable(ctx, id)
	if lookupErr != nil {
		return fmt.Errorf("DELETE returned HTTP %d, verification GET failed (%T)", resp.StatusCode, lookupErr)
	}
	if remaining != nil {
		return fmt.Errorf("variable still present after DELETE returned HTTP %d", resp.StatusCode)
	}
	return nil
}
