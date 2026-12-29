package nextgen

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"

	"github.com/antihax/optional"
)

func TestExecutionHistoryAccountOrgScopes(t *testing.T) {
	for _, scope := range []string{"account", "org"} {
		t.Run(scope, func(t *testing.T) {
			orgIdentifier := ""
			if scope == "org" {
				orgIdentifier = "example_org"
			}
			var calls []string
			var callsMu sync.Mutex
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				callsMu.Lock()
				calls = append(calls, r.URL.Path)
				callsMu.Unlock()
				if got := r.Header.Get("x-api-key"); got != "test-key" {
					t.Errorf("x-api-key was not propagated")
				}
				query := r.URL.Query()
				if got := query.Get("accountIdentifier"); got != "example_account" {
					t.Errorf("accountIdentifier = %q, want example_account", got)
				}
				if got := query.Get("orgIdentifier"); got != orgIdentifier {
					t.Errorf("orgIdentifier = %q, want %q", got, orgIdentifier)
				}
				if got := query.Get("projectIdentifier"); got != "" {
					t.Errorf("projectIdentifier = %q, want empty", got)
				}

				legacyScope := r.URL.Path == "/pipeline/api/pipelines/execution/summary" ||
					r.URL.Path == "/pipeline/api/pipelines/execution/summary/outline" ||
					r.URL.Path == "/pipeline/api/pipelines/execution/exec" ||
					r.URL.Path == "/pipeline/api/pipelines/execution/v2/exec"
				if legacyScope {
					if _, present := query["orgIdentifier"]; !present {
						t.Error("existing list method omitted orgIdentifier")
					}
					if _, present := query["projectIdentifier"]; !present {
						t.Error("existing list method omitted projectIdentifier")
					}
				} else {
					if scope == "account" {
						if _, present := query["orgIdentifier"]; present {
							t.Error("account-scoped filter included orgIdentifier")
						}
					} else if _, present := query["orgIdentifier"]; !present {
						t.Error("org-scoped filter omitted orgIdentifier")
					}
					if _, present := query["projectIdentifier"]; present {
						t.Error("non-project filter included projectIdentifier")
					}
					if got := query.Get("pipelineIdentifier"); got != "pipe" {
						t.Errorf("pipelineIdentifier = %q, want pipe", got)
					}
				}

				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/pipeline/api/pipelines/execution/exec", "/pipeline/api/pipelines/execution/v2/exec":
					if r.Method != http.MethodGet {
						t.Errorf("execution detail method = %s, want GET", r.Method)
					}
					_, _ = w.Write([]byte(`{"status":"SUCCESS","data":{"pipelineExecutionSummary":{"planExecutionId":"exec","status":"Running"}}}`))
				case "/pipeline/api/pipelines/execution/summary":
					if r.Method != http.MethodPost {
						t.Errorf("summary method = %s, want POST", r.Method)
					}
					_, _ = w.Write([]byte(`{"status":"SUCCESS","data":{"content":[]}}`))
				case "/pipeline/api/pipelines/execution/summary/outline":
					if r.Method != http.MethodPost {
						t.Errorf("outline method = %s, want POST", r.Method)
					}
					_, _ = w.Write([]byte(`{"status":"SUCCESS","data":{"content":[]}}`))
				case "/pipeline/api/pipelines/execution/list-repositories":
					if r.Method != http.MethodGet {
						t.Errorf("repositories method = %s, want GET", r.Method)
					}
					_, _ = w.Write([]byte(`{"status":"SUCCESS","data":{"repositories":["repo1"]}}`))
				case "/pipeline/api/pipelines/execution/list-branches":
					if r.Method != http.MethodGet {
						t.Errorf("branches method = %s, want GET", r.Method)
					}
					if got := query.Get("repoName"); got != "repo1" {
						t.Errorf("repoName = %q, want repo1", got)
					}
					_, _ = w.Write([]byte(`{"status":"SUCCESS","data":{"branches":["main"]}}`))
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
				}
			}))
			defer server.Close()

			cfg := NewConfiguration()
			cfg.BasePath = server.URL
			cfg.HTTPClient.RetryMax = 0
			client := NewAPIClient(cfg)
			ctx := context.WithValue(context.Background(), ContextAPIKey, APIKey{Key: "test-key"})

			for _, detailV2 := range []bool{false, true} {
				var detail ResponseDtoPipelineExecutionDetail
				var err error
				if detailV2 {
					detail, _, err = client.ExecutionDetailsApi.GetExecutionDetailV2(ctx, "example_account", orgIdentifier, "", "exec", nil)
				} else {
					detail, _, err = client.ExecutionDetailsApi.GetExecutionDetail(ctx, "example_account", orgIdentifier, "", "exec", nil)
				}
				if err != nil {
					t.Fatalf("get execution detail (v2=%t): %v", detailV2, err)
				}
				if detail.Data == nil || detail.Data.PipelineExecutionSummary == nil || detail.Data.PipelineExecutionSummary.Status != "Running" {
					t.Errorf("execution detail response (v2=%t) = %#v", detailV2, detail.Data)
				}
			}

			summary, _, err := client.ExecutionDetailsApi.GetListOfExecutions(ctx, "example_account", orgIdentifier, "", nil)
			if err != nil {
				t.Fatalf("list executions: %v", err)
			}
			if summary.Status != "SUCCESS" {
				t.Errorf("summary status = %q", summary.Status)
			}
			outline, _, err := client.ExecutionDetailsApi.GetListOfExecutionsOutline(ctx, "example_account", orgIdentifier, "", nil)
			if err != nil {
				t.Fatalf("list executions outline: %v", err)
			}
			if outline.Status != "SUCCESS" {
				t.Errorf("outline status = %q", outline.Status)
			}

			repositoryOpts := &ExecutionDetailsApiGetExecutionRepositoriesListOpts{PipelineIdentifier: optional.NewString("pipe")}
			branchOpts := &ExecutionDetailsApiGetExecutionBranchesListOpts{PipelineIdentifier: optional.NewString("pipe"), RepoName: optional.NewString("repo1")}
			if orgIdentifier != "" {
				repositoryOpts.OrgIdentifier = optional.NewString(orgIdentifier)
				branchOpts.OrgIdentifier = optional.NewString(orgIdentifier)
			}
			repositories, _, err := client.ExecutionDetailsApi.GetExecutionRepositoriesList(ctx, "example_account", repositoryOpts)
			if err != nil {
				t.Fatalf("list execution repositories: %v", err)
			}
			if repositories.Data == nil || !reflect.DeepEqual(repositories.Data.Repositories, []string{"repo1"}) {
				t.Errorf("repositories response = %#v", repositories.Data)
			}
			branches, _, err := client.ExecutionDetailsApi.GetExecutionBranchesList(ctx, "example_account", branchOpts)
			if err != nil {
				t.Fatalf("list execution branches: %v", err)
			}
			if branches.Data == nil || !reflect.DeepEqual(branches.Data.Branches, []string{"main"}) {
				t.Errorf("branches response = %#v", branches.Data)
			}

			want := []string{
				"/pipeline/api/pipelines/execution/exec",
				"/pipeline/api/pipelines/execution/v2/exec",
				"/pipeline/api/pipelines/execution/summary",
				"/pipeline/api/pipelines/execution/summary/outline",
				"/pipeline/api/pipelines/execution/list-repositories",
				"/pipeline/api/pipelines/execution/list-branches",
			}
			callsMu.Lock()
			gotCalls := append([]string(nil), calls...)
			callsMu.Unlock()
			if !reflect.DeepEqual(gotCalls, want) {
				t.Errorf("calls = %v, want %v", gotCalls, want)
			}
		})
	}
}

func TestExecutionHistoryFilterDecodeErrors(t *testing.T) {
	tests := []struct {
		name string
		path string
		call func(*APIClient, context.Context) (*http.Response, error)
	}{
		{
			name: "branches",
			path: "/pipeline/api/pipelines/execution/list-branches",
			call: func(client *APIClient, ctx context.Context) (*http.Response, error) {
				_, response, err := client.ExecutionDetailsApi.GetExecutionBranchesList(ctx, "example_account", nil)
				return response, err
			},
		},
		{
			name: "repositories",
			path: "/pipeline/api/pipelines/execution/list-repositories",
			call: func(client *APIClient, ctx context.Context) (*http.Response, error) {
				_, response, err := client.ExecutionDetailsApi.GetExecutionRepositoriesList(ctx, "example_account", nil)
				return response, err
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != test.path {
					t.Errorf("path = %q, want %q", r.URL.Path, test.path)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`<html>gateway response</html>`))
			}))
			defer server.Close()

			cfg := NewConfiguration()
			cfg.BasePath = server.URL
			cfg.HTTPClient.RetryMax = 0
			client := NewAPIClient(cfg)

			response, err := test.call(client, context.Background())
			if err == nil {
				t.Fatal("expected malformed 2xx response to return a decode error")
			}
			if response == nil {
				t.Error("expected HTTP response to be returned with the decode error")
			}
		})
	}
}
