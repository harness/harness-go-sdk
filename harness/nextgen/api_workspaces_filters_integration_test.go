//go:build iacm_integration

/*
IaCM Workspace Filters — Integration Tests (TestAccIacmWorkspaceFilters*)

# Required env vars:
	export HARNESS_ACCOUNT_ID='<account-id>'
	export HARNESS_PLATFORM_API_KEY='<pat-or-sa-key>'
	export HARNESS_IACM_TEST_ORG_ID='<org-id>'
	export HARNESS_IACM_TEST_PROJECT_ID='<project-id>'

	# Optional: write a per-run JSONL resource journal for reconciliation after interrupted runs
	export HARNESS_IACM_TEST_LOG_PATH='/tmp/iacm-filter-tests'

	# Verify env vars are set (without revealing values):
	for v in HARNESS_ACCOUNT_ID HARNESS_PLATFORM_API_KEY HARNESS_IACM_TEST_ORG_ID HARNESS_IACM_TEST_PROJECT_ID; do
	  if [ -n "${!v}" ]; then echo "$v=(set)"; else echo "$v=(MISSING)"; fi
	done

# Run all tests (tags + status + recovery + configuration phases):
	go test -tags=iacm_integration -v -run '^TestAccIacmWorkspaceFilters' \
	  -count=1 -timeout=55m ./harness/nextgen/

# Run tags-only tests (skips pipeline runs and secret creation, much faster):
	go test -tags=iacm_integration -v -run '^TestAccIacmWorkspaceFiltersTags' \
	  -count=1 -timeout=10m ./harness/nextgen/

# Run a single test:
	go test -tags=iacm_integration -v -run '^TestAccIacmWorkspaceFiltersTagsMatchBareKey$' \
	  -count=1 -timeout=10m ./harness/nextgen/

# Workspace fixture layout (created fresh per run, deleted on cleanup):
	ws-a: tags={env:prod, team:platform}   status after statusPhase: active
	ws-b: tags={env:dev,  team:sre}        status after statusPhase: drifted
	ws-c: tags={env:prod, region:east}     status after statusPhase: inactive
	ws-d: tags={}                          status after statusPhase: inactive

# Test phases (each phase depends on the previous being complete):
	checkOnlyTags               — tag filters only; no pipelines run
	checkStatusAndTagsAfterApply — apply a+b, drift b, then filter by status+tags
	checkStatusAfterReApply     — re-apply b to recover drift, verify active
	checkStatusAfterModifyingTfCfg — change Terraform version on c, verify apply_needed

Tests:
	TestAccIacmWorkspaceFiltersTagsIncludeUntaggedWorkspace
	  No filters → all four workspaces including untagged d.

	TestAccIacmWorkspaceFiltersTagsMatchBareKey
	  tags=team → a and b (both have that key, any value).

	TestAccIacmWorkspaceFiltersTagsMatchAnyBareKey
	  tags=team&tags=region → a, b (team) and c (region) — OR across bare keys.

	TestAccIacmWorkspaceFiltersTagsMatchExactValue
	  tags=env:prod → a and c (lowercase prod only).

	TestAccIacmWorkspaceFiltersTagsMatchMultipleValuesForSameKey
	  tags=env:prod&tags=env:dev → a, b, c — OR across values for the same key.

	TestAccIacmWorkspaceFiltersTagsCombineBareKeyAndValue
	  tags=team&tags=env:prod → a, b, c; a matches both and appears once.

	TestAccIacmWorkspaceFiltersMissingKeyReturnsNoMatches
	  tags=missing → empty result without an API error.

	TestAccIacmWorkspaceFiltersTagsMatchValuesCaseSensitively
	  tags=env:PROD → no matches (values are case-sensitive).

	TestAccIacmWorkspaceFiltersTagsDuplicateFiltersReturnOneWorkspace
	  tags=team:sre&tags=team:sre → b exactly once (no duplicates).

	TestAccIacmWorkspaceFiltersStatusActive
	  status=active → a only (after b is drifted).

	TestAccIacmWorkspaceFiltersStatusInactive
	  status=inactive → c and d (never applied).

	TestAccIacmWorkspaceFiltersStatusDrifted
	  status=drifted → b only.

	TestAccIacmWorkspaceFiltersStatusMatchAnyStatus
	  status=drifted&status=active → a and b.

	TestAccIacmWorkspaceFiltersStatusCombinedWithTags
	  tags=region&tags=team:sre + status=active&status=drifted → b only.

	TestAccIacmWorkspaceFiltersStatusDisjointTagsReturnNoMatches
	  tags=env:prod + status=drifted → no matches (only b is drifted, b has env:dev).

	TestAccIacmWorkspaceFiltersStatusDriftRecovery
	  Re-apply b → status=active → a and b both active.

	TestAccIacmWorkspaceFiltersConfigurationApplyNeeded
	  Change Terraform version on c → status=apply_needed → c only.
*/

package nextgen

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/antihax/optional"
	"github.com/harness/harness-go-sdk/harness/code"
	"github.com/harness/harness-go-sdk/harness/utils"

	"github.com/stretchr/testify/require"
)

// Requires HARNESS_ACCOUNT_ID, HARNESS_PLATFORM_API_KEY, HARNESS_IACM_TEST_ORG_ID
// and HARNESS_IACM_TEST_PROJECT_ID.
// HARNESS_IACM_TEST_LOG_PATH enables a run journal - this is optional
// go test -tags=iacm_integration ./harness/nextgen -run '^TestAccIacmWorkspaceFilters' -count=1 -timeout=55m -v
// Use the prefix TestAccIacmWorkspaceFiltersTags to skip pipelines and secrets.
// Expected IDs below are suffixes of the run's unique workspace prefix.

// List the run's workspaces without tag or status filters.
// Expect all four workspaces (a, b, c, d), including untagged d.
func TestAccIacmWorkspaceFiltersTagsIncludeUntaggedWorkspace(t *testing.T) {
	checkLiveWorkspaceFilters(t, checkOnlyTags, iacmParamsCombination{}, "a", "b", "c", "d")
}

// Filter by the team key without specifying a value.
// Expect a (platform) and b (sre), the two workspaces with that key.
func TestAccIacmWorkspaceFiltersTagsMatchBareKey(t *testing.T) {
	checkLiveWorkspaceFilters(t, checkOnlyTags, iacmParamsCombination{tagsOnly: []string{"team"}}, "a", "b")
}

// Check that repeated bare keys match team OR region.
// Expect a and b for team, plus c for region.
func TestAccIacmWorkspaceFiltersTagsMatchAnyBareKey(t *testing.T) {
	checkLiveWorkspaceFilters(t, checkOnlyTags, iacmParamsCombination{tagsOnly: []string{"team", "region"}}, "a", "b", "c")
}

// Filter by the exact key-value pair env:prod.
// Expect only a and c, both tagged with the lowercase value prod.
func TestAccIacmWorkspaceFiltersTagsMatchExactValue(t *testing.T) {
	checkLiveWorkspaceFilters(t, checkOnlyTags, iacmParamsCombination{valuedTags: []string{"env:prod"}}, "a", "c")
}

// Supply two alternatives for env to check same-key OR matching.
// Expect a and c for prod, plus b for dev.
func TestAccIacmWorkspaceFiltersTagsMatchMultipleValuesForSameKey(t *testing.T) {
	checkLiveWorkspaceFilters(t, checkOnlyTags, iacmParamsCombination{valuedTags: []string{"env:prod", "env:dev"}}, "a", "b", "c")
}

// Combine the bare key team with the pair env:prod.
// Expect a, b and c. Workspace a matches both filters and should appear once.
func TestAccIacmWorkspaceFiltersTagsCombineBareKeyAndValue(t *testing.T) {
	checkLiveWorkspaceFilters(t, checkOnlyTags, iacmParamsCombination{
		tagsOnly: []string{"team"}, valuedTags: []string{"env:prod"},
	}, "a", "b", "c")
}

// Search for a tag key named missing, which no fixture has.
// Expect an empty result without an API error.
func TestAccIacmWorkspaceFiltersTagsMissingKeyReturnsNoMatches(t *testing.T) {
	checkLiveWorkspaceFilters(t, checkOnlyTags, iacmParamsCombination{tagsOnly: []string{"missing"}})
}

// Search for env:PROD when a and c have env:prod.
// Expect no matches because tag values are case-sensitive.
func TestAccIacmWorkspaceFiltersTagsMatchValuesCaseSensitively(t *testing.T) {
	checkLiveWorkspaceFilters(t, checkOnlyTags, iacmParamsCombination{valuedTags: []string{"env:PROD"}})
}

// Send team:sre twice to check that repeated filters do not duplicate results.
// Expect workspace b exactly once.
func TestAccIacmWorkspaceFiltersTagsDuplicateFiltersReturnOneWorkspace(t *testing.T) {
	checkLiveWorkspaceFilters(t, checkOnlyTags, iacmParamsCombination{valuedTags: []string{"team:sre", "team:sre"}}, "b")
}

// Filter for active workspaces after introducing drift in b.
// Expect only a to remain active.
func TestAccIacmWorkspaceFiltersStatusActive(t *testing.T) {
	checkLiveWorkspaceFilters(t, checkStatusAndTagsAfterApply, iacmParamsCombination{statuses: []string{"active"}}, "a")
}

// Filter for inactive workspaces after applying Terraform to a and b.
// Expect c and d, the two workspaces that have never been applied.
func TestAccIacmWorkspaceFiltersStatusInactive(t *testing.T) {
	checkLiveWorkspaceFilters(t, checkStatusAndTagsAfterApply, iacmParamsCombination{statuses: []string{"inactive"}}, "c", "d")
}

// Change b's project variable outside Terraform and run drift detection.
// Expect only b to match the drifted status.
func TestAccIacmWorkspaceFiltersStatusDrifted(t *testing.T) {
	checkLiveWorkspaceFilters(t, checkStatusAndTagsAfterApply, iacmParamsCombination{statuses: []string{"drifted"}}, "b")
}

// Check that repeated statuses match active OR drifted.
// Expect a (active) and b (drifted).
func TestAccIacmWorkspaceFiltersStatusMatchAnyStatus(t *testing.T) {
	checkLiveWorkspaceFilters(t, checkStatusAndTagsAfterApply, iacmParamsCombination{statuses: []string{"drifted", "active"}}, "a", "b")
}

// Require (region OR team:sre) AND (active OR drifted).
// Expect only b. Workspace a lacks both tags and c is inactive.
func TestAccIacmWorkspaceFiltersStatusCombinedWithTags(t *testing.T) {
	checkLiveWorkspaceFilters(t, checkStatusAndTagsAfterApply, iacmParamsCombination{
		tagsOnly:   []string{"region"},
		valuedTags: []string{"team:sre"},
		statuses:   []string{"active", "drifted"},
	}, "b")
}

// Require both env:prod and drifted on the same workspace.
// Expect no matches. Only b has drifted, and its env value is dev.
func TestAccIacmWorkspaceFiltersStatusDisjointTagsReturnNoMatches(t *testing.T) {
	checkLiveWorkspaceFilters(t, checkStatusAndTagsAfterApply, iacmParamsCombination{
		valuedTags: []string{"env:prod"}, statuses: []string{"drifted"},
	})
}

// Reapply Terraform to b and verify that its variable returns to the original value.
// Expect both a and b to appear in the active results after recovery.
func TestAccIacmWorkspaceFiltersStatusDriftRecovery(t *testing.T) {
	checkLiveWorkspaceFilters(t, checkStatusAfterReApply, iacmParamsCombination{statuses: []string{"active"}}, "a", "b")
}

// Change the Terraform version on c without applying the new configuration.
// Expect only c to match apply_needed.
func TestAccIacmWorkspaceFiltersConfigurationApplyNeeded(t *testing.T) {
	checkLiveWorkspaceFilters(t, checkStatusAfterModifyingTfCfg, iacmParamsCombination{statuses: []string{"apply_needed"}}, "c")
}

type workspaceFilterPhase int

const (
	checkOnlyTags workspaceFilterPhase = iota
	checkStatusAndTagsAfterApply
	checkStatusAfterReApply
	checkStatusAfterModifyingTfCfg
)

type workspaceFilterCheck struct {
	params iacmParamsCombination
	want   []string
	err    error
}

type workspaceFilterRun struct {
	once   sync.Once
	checks map[workspaceFilterPhase][]*workspaceFilterCheck
}

var selectedWorkspaceFilters *workspaceFilterRun

// Top-level tests register serially before t.Parallel releases any of them.
// One test owns setup and cleanup. It executes only selected requests in lifecycle
// order, even with -shuffle or -parallel=1. Each test reports its own result.
func checkLiveWorkspaceFilters(t *testing.T, phase workspaceFilterPhase, params iacmParamsCombination, want ...string) {
	t.Helper()
	if testing.Short() {
		t.Skip("live IACM test")
	}
	if selectedWorkspaceFilters == nil {
		selectedWorkspaceFilters = &workspaceFilterRun{checks: make(map[workspaceFilterPhase][]*workspaceFilterCheck)}
	}
	run := selectedWorkspaceFilters
	check := &workspaceFilterCheck{params: params, want: want, err: fmt.Errorf("workspace fixture setup did not complete")}
	run.checks[phase] = append(run.checks[phase], check)
	t.Parallel()
	run.once.Do(func() {
		selectedWorkspaceFilters = nil // A subsequent -count iteration gets a fresh run.
		run.execute(t)
	})
	require.NoError(t, check.err)
}

// execute prepares each workspace state before running the checks that depend on it.
func (run *workspaceFilterRun) execute(t *testing.T) {
	key := os.Getenv("HARNESS_PLATFORM_API_KEY")
	resources := setupWorkspaceResources(t, key)

	run.runWorkspaceFilterTest(t, checkOnlyTags, resources)

	if len(run.checks[checkStatusAndTagsAfterApply]) > 0 || len(run.checks[checkStatusAfterReApply]) > 0 {
		resources.setupWorkspaceStatuses(t, key)
		run.runWorkspaceFilterTest(t, checkStatusAndTagsAfterApply, resources)
	}
	if len(run.checks[checkStatusAfterReApply]) > 0 {
		resources.recoverDrift(t)
		run.runWorkspaceFilterTest(t, checkStatusAfterReApply, resources)
	}
	if len(run.checks[checkStatusAfterModifyingTfCfg]) > 0 {
		resources.changeTerraformVersion(t)
		run.runWorkspaceFilterTest(t, checkStatusAfterModifyingTfCfg, resources)
	}
}

// Each selected case makes one SDK request with its own filter options.
func (run *workspaceFilterRun) runWorkspaceFilterTest(t *testing.T, phase workspaceFilterPhase, resources *workspaceFilterResources) {
	t.Helper()
	for _, testCase := range run.checks[phase] {
		rows, err := testCase.listWorkspaces(t.Context(), resources)
		if err == nil {
			err = testCase.verifyResult(rows, resources.prefix, resources.tags)
		}
		testCase.err = err
		if err != nil {
			resources.checkFailed = true
		}
	}
}

func (c *workspaceFilterCheck) listWorkspaces(ctx context.Context, f *workspaceFilterResources) ([]IacmWorkspaceResourceSummary, error) {
	opts := c.params.options()
	opts.SearchTerm = optional.NewString(f.prefix)
	rows, _, err := f.client.WorkspaceApi.WorkspacesListWorkspaces(ctx, f.org, f.project, f.account, opts)
	return rows, err
}

// Compare tags and statuses as well as the complete set of IDs, regardless of order.
func (c *workspaceFilterCheck) verifyResult(rows []IacmWorkspaceResourceSummary, prefix string, tags map[string]map[string]string) error {
	var got, want []string
	for _, suffix := range c.want {
		want = append(want, prefix+suffix)
	}
	for _, row := range rows {
		got = append(got, row.Identifier)
		if !maps.Equal(tags[row.Identifier], row.Tags) {
			return fmt.Errorf("%s: expected tags %v, got %v", row.Identifier, tags[row.Identifier], row.Tags)
		}
		if len(c.params.statuses) > 0 && !slices.Contains(c.params.statuses, row.Status) {
			return fmt.Errorf("%s: unexpected status %q", row.Identifier, row.Status)
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		return fmt.Errorf("expected workspace IDs %v, got %v", want, got)
	}
	return nil
}

type workspaceFilterResources struct {
	*workspaceFilterFixture
	tags map[string]map[string]string
}

// Create the repository and four workspaces once. Each creation registers its cleanup.
func setupWorkspaceResources(t *testing.T, key string) *workspaceFilterResources {
	t.Helper()
	scope, err := filterScopeFromEnv()
	require.NoError(t, err)
	if strings.TrimSpace(key) == "" {
		t.Fatal("HARNESS_PLATFORM_API_KEY is required")
	}
	cfg := NewConfiguration()
	cfg.BasePath = utils.BaseUrl
	scope.configureHTTP(cfg.HTTPClient)
	cfg.AddDefaultHeader("x-api-key", key)
	f := &workspaceFilterFixture{client: NewAPIClient(cfg), filterScope: scope, prefix: "hsf177rsrc" + strings.ToLower(rand.Text()[:10])}
	f.openJournal(t, os.Getenv("HARNESS_IACM_TEST_LOG_PATH"))
	f.record(t, "started", "run", f.prefix)
	f.createRepository(t, key)
	// Registered before the workspaces so cleanup removes references first.
	t.Cleanup(func() {
		if f.secretCreated {
			f.deleteSecret(t)
		}
	})
	a, b, c, d := f.prefix+"a", f.prefix+"b", f.prefix+"c", f.prefix+"d"
	tags := map[string]map[string]string{
		a: {"env": "prod", "team": "platform"},
		b: {"env": "dev", "team": "sre"},
		c: {"env": "prod", "region": "east"},
		d: {},
	}
	for _, id := range []string{a, b, c, d} {
		f.createWorkspace(t, id, tags[id])
	}
	return &workspaceFilterResources{workspaceFilterFixture: f, tags: tags}
}

// Leave a active, b drifted, and c and d inactive.
func (f *workspaceFilterResources) setupWorkspaceStatuses(t *testing.T, key string) {
	t.Helper()
	a, b := f.prefix+"a", f.prefix+"b"
	f.createSecret(t, key)
	for _, id := range []string{a, b} {
		f.enableProvider(t, id, f.tags[id])
		f.trackVariable(t, id+"var")
	}
	f.pipeline(t, "apply", a, b)
	f.waitForStatus(t, a, "active")
	f.waitForStatus(t, b, "active")
	f.checkVariable(t, a+"var", "original", "created")
	f.checkVariable(t, b+"var", "original", "created")
	f.changeVariable(t, b+"var")
	f.checkVariable(t, b+"var", "outsideTerraform", "verified")
	f.pipeline(t, "detect-drift", b)
	f.waitForStatus(t, b, "drifted")
}

func (f *workspaceFilterResources) recoverDrift(t *testing.T) {
	t.Helper()
	b := f.prefix + "b"
	f.pipeline(t, "apply", b)
	f.waitForStatus(t, b, "active")
	f.checkVariable(t, b+"var", "original", "restored")
}

func (f *workspaceFilterResources) changeTerraformVersion(t *testing.T) {
	t.Helper()
	c := f.prefix + "c"
	// An explicit change to the Terraform version moves an inactive workspace to apply_needed.
	update := IacmUpdateWorkspaceRequestBody{
		Name: c, Provisioner: "terraform", ProvisionerVersion: "1.5.7",
		Repository: f.prefix, RepositorySha: f.commit, RepositoryPath: ".", Tags: f.tags[c],
		TerraformVariables: map[string]IacmVariable{}, EnvironmentVariables: map[string]IacmVariable{},
		ProviderConnectors: []VariableSetConnector{},
	}
	_, _, err := f.client.WorkspaceApi.WorkspacesUpdateWorkspace(t.Context(), update, f.account, f.org, f.project, c)
	require.NoError(t, err)
	f.record(t, "updated", "workspace", c)
	f.waitForStatus(t, c, "apply_needed")
}

func (f *workspaceFilterFixture) createRepository(t *testing.T, key string) {
	t.Helper()
	cfg := code.NewConfiguration()
	cfg.AddDefaultHeader("x-api-key", key)
	cfg.BasePath = utils.BaseUrl + "/code/api/v1"
	f.filterScope.configureHTTP(cfg.HTTPClient)
	repos := code.NewAPIClient(cfg).RepositoryApi
	org, project := optional.NewString(f.org), optional.NewString(f.project)
	f.record(t, "creating", "repository", f.prefix)
	_, _, err := repos.CreateRepository(t.Context(), f.account, &code.RepositoryApiCreateRepositoryOpts{
		OrgIdentifier: org, ProjectIdentifier: project, Body: optional.NewInterface(code.OpenapiCreateRepositoryRequest{
			Identifier: f.prefix, DefaultBranch: "main", Readme: true,
		}),
	})
	require.NoError(t, err, "create repository %s", f.prefix)
	t.Cleanup(func() {
		_, _, err := repos.DeleteRepository(context.Background(), f.account, f.prefix, &code.RepositoryApiDeleteRepositoryOpts{OrgIdentifier: org, ProjectIdentifier: project})
		f.deleted(t, "repository", f.prefix, err)
	})
	f.record(t, "created", "repository", f.prefix)
	mainTF := fmt.Sprintf(`terraform {
  required_providers {
    harness = {
      source  = "harness/harness"
      version = "0.48.0"
    }
  }
}

provider "harness" {}

variable "marker_id" {
  type = string
  validation {
    condition     = can(regex("^%s[ab]var$", var.marker_id))
    error_message = "Expected this run's variable ID."
  }
}

resource "harness_platform_variables" "marker" {
  identifier  = var.marker_id
  name        = var.marker_id
  description = %q
  org_id      = %q
  project_id  = %q
  type        = "String"

  spec {
    value_type  = "FIXED"
    fixed_value = "original"
  }
}
`, f.prefix, f.prefix, f.org, f.project)
	action, encoding := code.CREATE_GitFileAction, code.UTF8_EnumContentEncodingType
	commit, _, err := repos.CommitFiles(t.Context(), f.account, f.prefix, &code.RepositoryApiCommitFilesOpts{
		OrgIdentifier: org, ProjectIdentifier: project, Body: optional.NewInterface(code.OpenapiCommitFilesRequest{
			Branch: "main", Title: "Add Terraform workspace fixture", Actions: []code.RepoCommitFileAction{
				{Action: &action, Encoding: &encoding, Path: "main.tf", Payload: mainTF},
			},
		}),
	})
	require.NoError(t, err, "commit main.tf")
	require.NotEmpty(t, commit.CommitId)
	f.commit = commit.CommitId
	f.record(t, "created", "commit", f.commit)
}

func (f *workspaceFilterFixture) createWorkspace(t *testing.T, id string, tags map[string]string) {
	t.Helper()
	body := IacmCreateWorkspaceRequestBody{
		Identifier: id, Name: id, Provisioner: "terraform", ProvisionerVersion: "1.5.6",
		Repository: f.prefix, RepositorySha: f.commit, RepositoryPath: ".", Tags: tags,
		TerraformVariables: map[string]IacmVariable{}, EnvironmentVariables: map[string]IacmVariable{},
		ProviderConnectors: []VariableSetConnector{},
	}
	f.record(t, "creating", "workspace", id)
	_, _, err := f.client.WorkspaceApi.WorkspacesCreateWorkspace(t.Context(), body, f.account, f.org, f.project)
	require.NoError(t, err, "create workspace %s", id)
	t.Cleanup(func() {
		_, err := f.client.WorkspaceApi.WorkspacesDestroyWorkspace(context.Background(), f.org, f.project, id, f.account)
		f.deleted(t, "workspace", id, err)
	})
	f.record(t, "created", "workspace", id)
}

func (f *workspaceFilterFixture) waitForStatus(t *testing.T, id, want string) {
	t.Helper()
	var last string
	for deadline := time.Now().Add(90 * time.Second); time.Now().Before(deadline); time.Sleep(3 * time.Second) {
		ws, _, err := f.client.WorkspaceApi.WorkspacesShowWorkspace(t.Context(), f.org, f.project, id, f.account)
		require.NoError(t, err)
		last = ws.Status
		if last == want {
			f.record(t, want, "workspace", id)
			return
		}
	}
	t.Fatalf("workspace %s expected %s, last status %s", id, want, last)
}

func (f *workspaceFilterFixture) pipeline(t *testing.T, command string, workspaces ...string) {
	t.Helper()
	id := f.prefix + strings.ReplaceAll(command, "-", "") + strings.TrimPrefix(workspaces[0], f.prefix)
	type object = map[string]any
	var stages []object
	for _, ws := range workspaces {
		var steps []object
		for _, cmd := range []string{"init", "plan", command} {
			stepID := strings.ReplaceAll(cmd, "-", "_")
			steps = append(steps, object{"step": object{
				"identifier": stepID, "name": stepID, "type": "IACMTerraformPlugin",
				"timeout": "5m", "spec": object{"command": cmd},
			}})
		}
		stages = append(stages, object{"stage": object{
			"identifier": ws, "name": ws, "type": "IACM",
			"spec": object{
				"workspace": ws,
				"platform":  object{"os": "Linux", "arch": "Amd64"},
				"runtime":   object{"type": "Cloud", "spec": object{}},
				"execution": object{"steps": steps},
			},
		}})
	}
	body, err := json.Marshal(object{"pipeline": object{
		"identifier": id, "name": id, "orgIdentifier": f.org, "projectIdentifier": f.project, "stages": stages,
	}})
	require.NoError(t, err)
	ctx := t.Context()
	f.record(t, "creating", "pipeline", id)
	_, _, err = f.client.PipelinesApi.PostPipelineV2(ctx, string(body), f.account, f.org, f.project, nil)
	require.NoError(t, err, "create pipeline %s", id)
	t.Cleanup(func() {
		_, _, err := f.client.PipelinesApi.DeletePipeline(context.Background(), f.account, f.org, f.project, id, nil)
		f.deleted(t, "pipeline", id, err)
	})
	f.record(t, "created", "pipeline", id)
	run, _, err := f.client.ExecuteApi.PostPipelineExecuteWithInputSetYaml(ctx, f.account, f.org, f.project, "IACM", id,
		&ExecuteApiPostPipelineExecuteWithInputSetYamlOpts{Body: optional.NewInterface("{}")})
	require.NoError(t, err, "execute pipeline %s", id)
	require.NotNil(t, run.Data)
	require.NotNil(t, run.Data.PlanExecution)
	execution := run.Data.PlanExecution.Uuid
	require.NotEmpty(t, execution)
	f.record(t, "started", "execution", execution)
	t.Logf("pipeline %s execution %s", id, execution)
	var last string
	for deadline := time.Now().Add(12 * time.Minute); time.Now().Before(deadline); {
		time.Sleep(10 * time.Second)
		result, _, err := f.client.ExecutionDetailsApi.GetExecutionDetail(ctx, f.account, f.org, f.project, execution, nil)
		require.NoError(t, err)
		require.NotNil(t, result.Data)
		require.NotNil(t, result.Data.PipelineExecutionSummary)
		if status := result.Data.PipelineExecutionSummary.Status; status != last {
			last = status
			f.record(t, last, "execution", execution)
		}
		switch strings.ToLower(last) {
		case "success", "succeeded":
			return
		case "failed", "failure":
			// Harness reports detected drift as a failed step. The caller
			// must still verify the transition from active to drifted.
			if command == "detect-drift" {
				return
			}
			fallthrough
		case "errored", "aborted", "expired", "rejected", "terminated", "skipped":
			t.Fatalf("pipeline %s execution %s ended with %s", id, execution, last)
		}
	}
	t.Fatalf("pipeline %s execution %s timed out with %s", id, execution, last)
}

func (f *workspaceFilterFixture) createSecret(t *testing.T, key string) {
	t.Helper()
	id := f.prefix + "key"
	secret := &Secret{Type_: SecretTypes.SecretText, Identifier: id, Name: id,
		OrgIdentifier: f.org, ProjectIdentifier: f.project,
		Text: &SecretTextSpec{Type_: SecretSpecTypes.Text, ValueType: SecretTextValueTypes.Inline,
			SecretManagerIdentifier: "harnessSecretManager", Value: key}}
	f.record(t, "creating", "secret", id)
	_, resp, err := f.client.SecretsApi.PostSecret(t.Context(), SecretRequestWrapper{Secret: secret}, f.account, &SecretsApiPostSecretOpts{
		OrgIdentifier: optional.NewString(f.org), ProjectIdentifier: optional.NewString(f.project),
	})
	// An accepted POST may still fail client-side decoding. Schedule deletion even then.
	if resp != nil && resp.StatusCode >= 200 && resp.StatusCode < 300 {
		f.secretCreated = true
		f.record(t, "created", "secret", id)
	}
	if err != nil || !f.secretCreated {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("create project secret %s failed (HTTP %d)", id, status)
	}
}

func (f *workspaceFilterFixture) deleteSecret(t *testing.T) {
	id := f.prefix + "key"
	result, _, err := f.client.SecretsApi.DeleteSecretV2(context.Background(), id, f.account, &SecretsApiDeleteSecretV2Opts{
		OrgIdentifier: optional.NewString(f.org), ProjectIdentifier: optional.NewString(f.project),
	})
	if err == nil && !result.Data {
		err = fmt.Errorf("secret deletion was not confirmed")
	}
	f.deleted(t, "secret", id, err)
}

func (f *workspaceFilterFixture) enableProvider(t *testing.T, id string, tags map[string]string) {
	t.Helper()
	update := IacmUpdateWorkspaceRequestBody{
		Name: id, Provisioner: "terraform", ProvisionerVersion: "1.5.6",
		Repository: f.prefix, RepositorySha: f.commit, RepositoryPath: ".", Tags: tags,
		TerraformVariables: map[string]IacmVariable{
			"marker_id": {Key: "marker_id", Value: id + "var", ValueType: "string"},
		},
		EnvironmentVariables: map[string]IacmVariable{
			"HARNESS_ACCOUNT_ID":       {Key: "HARNESS_ACCOUNT_ID", Value: f.account, ValueType: "string"},
			"HARNESS_PLATFORM_API_KEY": {Key: "HARNESS_PLATFORM_API_KEY", Value: f.prefix + "key", ValueType: "secret"},
		},
		ProviderConnectors: []VariableSetConnector{},
	}
	_, _, err := f.client.WorkspaceApi.WorkspacesUpdateWorkspace(t.Context(), update, f.account, f.org, f.project, id)
	require.NoError(t, err, "configure %s", id)
	f.record(t, "configured", "workspace", id)
}

// Register before launching Terraform. A failed pipeline can still have
// created a variable. Delete only an exact, project-scoped ownership match.
func (f *workspaceFilterFixture) trackVariable(t *testing.T, id string) {
	t.Helper()
	existing, err := f.variable(t.Context(), id)
	require.NoError(t, err)
	require.Nil(t, existing, "variable already exists")
	f.record(t, "planned", "variable", id)
	t.Cleanup(func() {
		ctx := context.Background()
		v, err := f.variable(ctx, id)
		if err == nil && v == nil {
			f.record(t, "absent", "variable", id)
			return
		}
		if err == nil {
			f.record(t, "found", "variable", id)
			err = f.deleteAndVerifyVariable(ctx, id)
			if err != nil {
				t.Logf("variable %s: %v", id, err)
			}
		}
		f.deleted(t, "variable", id, err)
	})
}

func (f *workspaceFilterFixture) checkVariable(t *testing.T, id, want, event string) {
	t.Helper()
	v, err := f.variable(t.Context(), id)
	require.NoError(t, err)
	require.NotNil(t, v)
	require.NotNil(t, v.Spec)
	require.Equal(t, want, v.Spec.FixedValue)
	f.record(t, event, "variable", id)
}

func (f *workspaceFilterFixture) changeVariable(t *testing.T, id string) {
	t.Helper()
	v, err := f.variable(t.Context(), id)
	require.NoError(t, err)
	require.NotNil(t, v)
	require.NotNil(t, v.Spec)
	v.Spec.FixedValue = "outsideTerraform"
	_, _, err = f.client.VariablesApi.UpdateVariable(t.Context(), VariableRequestDto{Variable: v}, f.account)
	require.NoError(t, err)
	f.record(t, "changed", "variable", id)
}
