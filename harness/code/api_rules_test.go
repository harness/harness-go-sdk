package code

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/antihax/optional"
	"github.com/stretchr/testify/require"
)

func TestRulesApiService_SpaceRuleLifecycle(t *testing.T) {
	ruleType := BRANCH_OpenapiRuleType
	state := ACTIVE_EnumRuleState
	rule := &OpenapiRule{
		Identifier: "protect_main",
		Type_:      &ruleType,
		State:      &state,
		Pattern: &ProtectionPattern{
			Default_: true,
		},
		RepoTarget: &ProtectionRepoTarget{
			Include: &ProtectionRepoTargetFilter{
				Ids:      []int32{101, 102},
				Patterns: []string{"service-*"},
			},
			Exclude: &ProtectionRepoTargetFilter{
				Ids:      []int32{103},
				Patterns: []string{"*-sandbox"},
			},
		},
	}

	var requests []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.RequestURI())
		require.Equal(t, "acct", r.URL.Query().Get("accountIdentifier"))

		switch r.Method {
		case http.MethodPost:
			require.Equal(t, "/rules", r.URL.Path)
			require.Equal(t, "org", r.URL.Query().Get("orgIdentifier"))
			require.Equal(t, "proj", r.URL.Query().Get("projectIdentifier"))
			assertRepoTargetBody(t, r)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"identifier":"protect_main","repo_target":{"include":{"ids":[101,102],"patterns":["service-*"]},"exclude":{"ids":[103],"patterns":["*-sandbox"]}}}`))
		case http.MethodGet:
			require.Equal(t, "/rules/protect_main", r.URL.Path)
			require.Equal(t, "org", r.URL.Query().Get("orgIdentifier"))
			require.False(t, r.URL.Query().Has("projectIdentifier"))
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"identifier":"protect_main","repo_target":{"include":{"patterns":["service-*"]}}}`))
		case http.MethodPatch:
			require.Equal(t, "/rules/protect_main", r.URL.Path)
			assertRepoTargetBody(t, r)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"identifier":"protect_main"}`))
		case http.MethodDelete:
			require.Equal(t, "/rules/protect_main", r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Fatalf("unexpected method %s", r.Method)
		}
	}))
	t.Cleanup(srv.Close)

	cfg := NewConfiguration()
	cfg.BasePath = srv.URL
	client := NewAPIClient(cfg)
	ctx := context.Background()

	created, resp, err := client.RulesApi.SpaceRuleAdd(ctx, "acct", &RulesApiSpaceRuleAddOpts{
		Body:              optional.NewInterface(rule),
		OrgIdentifier:     optional.NewString("org"),
		ProjectIdentifier: optional.NewString("proj"),
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	require.Equal(t, rule.RepoTarget, created.RepoTarget)

	got, resp, err := client.RulesApi.SpaceRuleGet(ctx, "acct", "protect_main", &RulesApiSpaceRuleGetOpts{
		OrgIdentifier: optional.NewString("org"),
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, []string{"service-*"}, got.RepoTarget.Include.Patterns)

	_, resp, err = client.RulesApi.SpaceRuleUpdate(ctx, "acct", "protect_main", &RulesApiSpaceRuleUpdateOpts{
		Body:              optional.NewInterface(rule),
		OrgIdentifier:     optional.NewString("org"),
		ProjectIdentifier: optional.NewString("proj"),
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	resp, err = client.RulesApi.SpaceRuleDelete(ctx, "acct", "protect_main", &RulesApiSpaceRuleDeleteOpts{
		OrgIdentifier:     optional.NewString("org"),
		ProjectIdentifier: optional.NewString("proj"),
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	require.Len(t, requests, 4)
}

func TestOpenapiRule_OmitsEmptyRepoTarget(t *testing.T) {
	body, err := json.Marshal(&OpenapiRule{Identifier: "protect_main"})
	require.NoError(t, err)
	require.NotContains(t, string(body), "repo_target")
}

func assertRepoTargetBody(t *testing.T, r *http.Request) {
	t.Helper()
	var body map[string]interface{}
	require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
	require.Equal(t, map[string]interface{}{
		"include": map[string]interface{}{
			"ids":      []interface{}{float64(101), float64(102)},
			"patterns": []interface{}{"service-*"},
		},
		"exclude": map[string]interface{}{
			"ids":      []interface{}{float64(103)},
			"patterns": []interface{}{"*-sandbox"},
		},
	}, body["repo_target"])
}
