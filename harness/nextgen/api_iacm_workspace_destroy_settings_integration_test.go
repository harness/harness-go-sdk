// Exclude integration tests from the default test run.
//go:build iacm_integration

/*
IaCM Workspace Destroy Settings — Integration Tests (TestAccIacmWorkspaceDestroySettings*)

# Required env vars:
	export HARNESS_ACCOUNT_ID='<account-id>'
	export HARNESS_PLATFORM_API_KEY='<pat-or-sa-key>'
	export HARNESS_IACM_TEST_ORG_ID='<org-id>'
	export HARNESS_IACM_TEST_PROJECT_ID='<project-id>'

	# Optional: write a per-run JSONL resource journal for reconciliation after interrupted runs
	export HARNESS_IACM_TEST_LOG_PATH='/tmp/iacm-destroy-settings-tests'

	# Verify env vars are set (without revealing values):
	for v in HARNESS_ACCOUNT_ID HARNESS_PLATFORM_API_KEY HARNESS_IACM_TEST_ORG_ID HARNESS_IACM_TEST_PROJECT_ID; do
	  if [ -n "${!v}" ]; then echo "$v=(set)"; else echo "$v=(MISSING)"; fi
	done

# Run all tests (lifecycle and validation):
	go test -tags=iacm_integration ./harness/nextgen \
  		-run '^TestAccIacmWorkspaceDestroySettings' -v -count=1 -timeout=10m

# Test execution order:
	Selected tests share one workspace. Each run starts with a 30-day TTL and
	workspace deletion two days after destruction, even for a single test.
	Date and retention updates run before validation checks. Disable runs last.
	Cleanup disables any remaining schedule and removes the workspace and repository.
	With -short, the live tests skip before creating resources.

Tests:
	TestAccIacmWorkspaceDestroySettingsLifecycleDelays
	  Enable a 30-day TTL and a two-day deletion delay. Verify the workspace override,
	  assigned pipeline and delay fields returned by GET.

	TestAccIacmWorkspaceDestroySettingsLifecycleDates
	  Switch to destroy and deletion dates 35 and 37 days from today in UTC.
	  GET must return both dates and clear the previous delays.

	TestAccIacmWorkspaceDestroySettingsLifecycleRetainWorkspace
	  Set a 40-day TTL with delete_workspace=false. GET must show an enabled TTL
	  with no workspace deletion schedule.

	TestAccIacmWorkspaceDestroySettingsLifecycleDisable
	  DELETE disables the schedule. GET must return enabled=false and source=disabled.

	TestAccIacmWorkspaceDestroySettingsRejectsConflictingSchedules
	  Submit both a destroy delay and a date. Expect HTTP 400 and unchanged settings.

	TestAccIacmWorkspaceDestroySettingsRejectsMissingDeleteSchedule
	  Enable workspace deletion without a delay or date. Expect HTTP 400 and unchanged settings.

	TestAccIacmWorkspaceDestroySettingsRejectsEarlyDeleteDate
	  Schedule workspace deletion before destruction. Expect HTTP 400 and unchanged settings.
*/

package nextgen

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/antihax/optional"
	"github.com/harness/harness-go-sdk/harness/code"
	"github.com/harness/harness-go-sdk/harness/utils"
	"github.com/hashicorp/go-retryablehttp"
	"github.com/stretchr/testify/require"
)

// Each run owns a private repository, one workspace and its destroy schedule.
// The repository and workspace use the same unique identifier.
type workspaceDestroySettingsTestResources struct {
	destroySettingsScope
	client      *APIClient
	journal     *os.File
	active      bool
	checkFailed bool
}

func destroySettingsScopeFromEnv(id string) (destroySettingsScope, error) {
	valid := regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
	scope := destroySettingsScope{id: id}
	for _, field := range []struct {
		name  string
		value *string
	}{
		{"HARNESS_ACCOUNT_ID", &scope.account},
		{"HARNESS_IACM_TEST_ORG_ID", &scope.org},
		{"HARNESS_IACM_TEST_PROJECT_ID", &scope.project},
	} {
		*field.value = os.Getenv(field.name)
		if !valid.MatchString(*field.value) {
			return destroySettingsScope{}, fmt.Errorf("%s must be set to a valid identifier", field.name)
		}
	}
	return scope, nil
}

// Apply the same scope checks to setup, SDK calls and cleanup.
func (scope destroySettingsScope) configureHTTP(client *retryablehttp.Client) {
	client.RetryMax = 0
	client.Logger = nil
	client.HTTPClient = &http.Client{
		Timeout:       45 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: destroySettingsTransport(func(req *http.Request) (*http.Response, error) {
			current, err := destroySettingsScopeFromEnv(scope.id)
			if err == nil && current == scope && scope.allows(req) {
				return http.DefaultTransport.RoundTrip(req)
			}
			if req.Body != nil {
				_ = req.Body.Close()
			}
			if err != nil {
				return nil, err
			}
			return nil, errors.New("blocked destroy settings test request outside the current run's scope")
		}),
	}
}

func (f *workspaceDestroySettingsTestResources) openJournal(t *testing.T, dir string) {
	t.Helper()
	if dir == "" {
		return
	}
	now := time.Now().Format("01-02-15-04-05")
	dir = strings.ReplaceAll(dir, "<MM-dd-hh-mm-ss>", now)
	require.NoError(t, os.MkdirAll(dir, 0700))
	name := filepath.Join(dir, f.id+"-"+now+".jsonl")
	file, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	require.NoError(t, err)
	f.journal = file
	t.Logf("IaCM destroy settings journal: %s", name)
	t.Cleanup(func() {
		outcome := "passed"
		if t.Failed() || f.checkFailed {
			outcome = "failed"
		}
		f.record(t, outcome, "run", f.id)
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	})
}

// Record identifiers only. Persist creation intent before each write to Harness.
func (f *workspaceDestroySettingsTestResources) record(t *testing.T, event, kind, id string) {
	t.Helper()
	t.Logf("%s/%s %s %s %s", f.org, f.project, event, kind, id)
	if f.journal == nil {
		return
	}
	err := json.NewEncoder(f.journal).Encode(map[string]string{
		"time": time.Now().Format(time.RFC3339Nano), "run": f.id, "account": f.account,
		"org": f.org, "project": f.project, "event": event, "kind": kind, "id": id,
	})
	if err == nil {
		err = f.journal.Sync()
	}
	if err != nil {
		t.Errorf("write destroy settings journal: %v", err)
		if event == "started" || event == "creating" {
			t.FailNow()
		}
	}
}

func (f *workspaceDestroySettingsTestResources) deleted(t *testing.T, kind, id string, err error) {
	t.Helper()
	if err != nil {
		f.record(t, "cleanup_failed", kind, id)
		t.Errorf("could not delete %s %s (%T)", kind, id, err)
		return
	}
	f.record(t, "deleted", kind, id)
}

func newDestroySettingsWorkspace(t *testing.T) *workspaceDestroySettingsTestResources {
	t.Helper()
	id := "hsf181" + strings.ToLower(rand.Text()[:12])
	scope, err := destroySettingsScopeFromEnv(id)
	require.NoError(t, err)
	key := os.Getenv("HARNESS_PLATFORM_API_KEY")
	if strings.TrimSpace(key) == "" {
		t.Fatal("HARNESS_PLATFORM_API_KEY is required")
	}
	cfg := NewConfiguration()
	cfg.BasePath = utils.BaseUrl
	scope.configureHTTP(cfg.HTTPClient)
	cfg.AddDefaultHeader("x-api-key", key)
	f := &workspaceDestroySettingsTestResources{client: NewAPIClient(cfg), destroySettingsScope: scope}
	f.openJournal(t, os.Getenv("HARNESS_IACM_TEST_LOG_PATH"))
	f.record(t, "started", "run", id)

	repoCfg := code.NewConfiguration()
	repoCfg.BasePath = utils.BaseUrl + "/code/api/v1"
	scope.configureHTTP(repoCfg.HTTPClient)
	repoCfg.AddDefaultHeader("x-api-key", key)
	repos := code.NewAPIClient(repoCfg).RepositoryApi
	org, project := optional.NewString(f.org), optional.NewString(f.project)
	f.record(t, "creating", "repository", id)
	_, _, err = repos.CreateRepository(t.Context(), f.account, &code.RepositoryApiCreateRepositoryOpts{
		OrgIdentifier: org, ProjectIdentifier: project, Body: optional.NewInterface(code.OpenapiCreateRepositoryRequest{
			Identifier: id, DefaultBranch: "main", Readme: true, IsPublic: false,
		}),
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _, err := repos.DeleteRepository(context.Background(), f.account, id, &code.RepositoryApiDeleteRepositoryOpts{OrgIdentifier: org, ProjectIdentifier: project})
		f.deleted(t, "repository", id, err)
	})
	f.record(t, "created", "repository", id)

	// TTL uses the workspace destroy assignment. No actual pipeline is created or run.
	body := IacmCreateWorkspaceRequestBody{
		Identifier: id, Name: id, Provisioner: "terraform", ProvisionerVersion: "1.5.6",
		Repository: id, RepositoryBranch: "main", ProviderConnectors: []VariableSetConnector{},
		TerraformVariables: map[string]IacmVariable{}, EnvironmentVariables: map[string]IacmVariable{},
		DefaultPipelines: map[string]IacmDefaultPipelineOverride{"destroy": {WorkspacePipeline: id + "destroy"}},
	}
	f.record(t, "creating", "workspace", id)
	_, _, err = f.client.WorkspaceApi.WorkspacesCreateWorkspace(t.Context(), body, f.account, f.org, f.project)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := f.client.WorkspaceApi.WorkspacesDestroyWorkspace(context.Background(), f.org, f.project, id, f.account)
		f.deleted(t, "workspace", id, err)
	})
	f.record(t, "created", "workspace", id)
	return f
}

// Enable destruction and subsequent workspace deletion with relative delays.
func TestAccIacmWorkspaceDestroySettingsLifecycleDelays(t *testing.T) {
	checkLiveDestroySettings(t, destroyDelays)
}

// Switching to dates must clear the old delay fields.
func TestAccIacmWorkspaceDestroySettingsLifecycleDates(t *testing.T) {
	checkLiveDestroySettings(t, destroyDates)
}

// Keep infrastructure destruction enabled and remove workspace deletion.
func TestAccIacmWorkspaceDestroySettingsLifecycleRetainWorkspace(t *testing.T) {
	checkLiveDestroySettings(t, destroyRetainWorkspace)
}

// Disabling TTL must opt out even if the project has a default schedule.
func TestAccIacmWorkspaceDestroySettingsLifecycleDisable(t *testing.T) {
	checkLiveDestroySettings(t, destroyDisable)
}

func TestAccIacmWorkspaceDestroySettingsRejectsConflictingSchedules(t *testing.T) {
	checkLiveDestroySettings(t, destroyConflict)
}

func TestAccIacmWorkspaceDestroySettingsRejectsMissingDeleteSchedule(t *testing.T) {
	checkLiveDestroySettings(t, destroyMissingDelete)
}

func TestAccIacmWorkspaceDestroySettingsRejectsEarlyDeleteDate(t *testing.T) {
	checkLiveDestroySettings(t, destroyEarlyDelete)
}

type destroySettingsCase int

const (
	destroyDelays destroySettingsCase = iota
	destroyDates
	destroyRetainWorkspace
	destroyConflict
	destroyMissingDelete
	destroyEarlyDelete
	destroyDisable
)

type destroySettingsRun struct {
	once   sync.Once
	checks map[destroySettingsCase]error
}

var selectedDestroySettings *destroySettingsRun

// Register selected tests before t.Parallel and execute each case once.
// Only the owner changes the shared workspace. Every selected test reports its own result.
func checkLiveDestroySettings(t *testing.T, testCase destroySettingsCase) {
	t.Helper()
	if testing.Short() {
		t.Skip("live IaCM test")
	}
	if selectedDestroySettings == nil {
		selectedDestroySettings = &destroySettingsRun{checks: make(map[destroySettingsCase]error)}
	}
	run := selectedDestroySettings
	run.checks[testCase] = errors.New("destroy settings test setup did not finish")
	t.Parallel()
	run.once.Do(func() {
		selectedDestroySettings = nil // Fresh resources for each -count iteration.
		run.execute(t)
	})
	require.NoError(t, run.checks[testCase])
}

func (run *destroySettingsRun) execute(t *testing.T) {
	t.Helper()
	f := newDestroySettingsWorkspace(t)
	initial, err := f.read(t.Context())
	require.NoError(t, err)
	require.NotEqual(t, "workspace", initial.Source, "new workspace already has an override")
	t.Cleanup(func() {
		if f.active {
			err := f.disable(context.Background())
			f.deleted(t, "ephemeral-config", f.id, err)
		}
	})
	// Seed a known state even if only an update, rejection or disable was selected.
	delay := IacmWorkspaceDestroySettingsRequest{
		DestroyDelayValue: 30, DestroyDelayUnit: "days", DeleteWorkspace: true, DeleteDelayValue: 2, DeleteDelayUnit: "days",
	}
	err = f.save(t, delay)
	if _, ok := run.checks[destroyDelays]; ok {
		run.checks[destroyDelays] = err
	}
	require.NoError(t, err, "create initial workspace TTL")
	now := time.Now().UTC()
	future := func(days int) string { return now.AddDate(0, 0, days).Format(time.DateOnly) }
	for testCase := destroyDates; testCase <= destroyDisable; testCase++ {
		if _, selected := run.checks[testCase]; !selected {
			continue
		}
		var checkErr error
		switch testCase {
		case destroyDates:
			checkErr = f.save(t, IacmWorkspaceDestroySettingsRequest{
				DestroyOnDate: future(35), DeleteWorkspace: true, DeleteOnDate: future(37),
			})
		case destroyRetainWorkspace:
			checkErr = f.save(t, IacmWorkspaceDestroySettingsRequest{
				DestroyDelayValue: 40, DestroyDelayUnit: "days", DeleteWorkspace: false,
			})
		case destroyConflict:
			bad := delay
			bad.DestroyOnDate = future(35)
			checkErr = f.reject(t.Context(), bad, "destroy schedule")
		case destroyMissingDelete:
			bad := delay
			bad.DeleteDelayValue, bad.DeleteDelayUnit = 0, ""
			checkErr = f.reject(t.Context(), bad, "delete schedule")
		case destroyEarlyDelete:
			checkErr = f.reject(t.Context(), IacmWorkspaceDestroySettingsRequest{
				DestroyOnDate: future(35), DeleteWorkspace: true, DeleteOnDate: future(34),
			}, "must be after")
		case destroyDisable:
			checkErr = f.disable(t.Context())
			if checkErr == nil {
				f.deleted(t, "ephemeral-config", f.id, nil)
			}
		}
		run.checks[testCase] = checkErr
		if checkErr != nil {
			f.checkFailed = true
		}
	}
}

func (f *workspaceDestroySettingsTestResources) read(ctx context.Context) (IacmWorkspaceDestroySettingsResponse, error) {
	state, _, err := f.client.WorkspaceApi.GetIacmWorkspaceDestroySettings(ctx, f.account, f.org, f.project, f.id, "terraform")
	return state, err
}

func (f *workspaceDestroySettingsTestResources) put(ctx context.Context, body IacmWorkspaceDestroySettingsRequest) (IacmWorkspaceDestroySettingsResult, *http.Response, error) {
	body.PipelineId = f.id + "destroy"
	body.Provisioner = "terraform"
	return f.client.WorkspaceApi.UpsertIacmWorkspaceDestroySettings(ctx, f.account, f.org, f.project, f.id, body)
}

func (f *workspaceDestroySettingsTestResources) save(t *testing.T, body IacmWorkspaceDestroySettingsRequest) error {
	t.Helper()
	event := "updated"
	if !f.active {
		f.record(t, "creating", "ephemeral-config", f.id)
		event = "created"
		f.active = true // Attempt cleanup even if the PUT response is lost.
	}
	result, _, err := f.put(t.Context(), body)
	if err != nil {
		return fmt.Errorf("save workspace TTL: %w", err)
	}
	f.record(t, event, "ephemeral-config", f.id)
	if result.Status == "" {
		return errors.New("missing PUT status")
	}
	state, err := f.read(t.Context())
	if err != nil {
		return err
	}
	if !state.Enabled || state.Source != "workspace" || state.Provisioner != "terraform" || state.PipelineId != f.id+"destroy" || state.DestroyAt == "" {
		return fmt.Errorf("unexpected workspace TTL state: %+v", state)
	}
	// Compare every input, including the zero values of fields cleared on update.
	if state.TTLValue != body.DestroyDelayValue || state.TTLUnit != body.DestroyDelayUnit || state.DestroyOnDate != body.DestroyOnDate ||
		state.DeleteWorkspace != body.DeleteWorkspace || state.DeleteDelayValue != body.DeleteDelayValue ||
		state.DeleteDelayUnit != body.DeleteDelayUnit || state.DeleteOnDate != body.DeleteOnDate {
		return fmt.Errorf("schedule mismatch: sent %+v, read %+v", body, state)
	}
	return nil
}

func (f *workspaceDestroySettingsTestResources) reject(ctx context.Context, body IacmWorkspaceDestroySettingsRequest, message string) error {
	before, err := f.read(ctx)
	if err != nil {
		return err
	}
	_, resp, err := f.put(ctx, body)
	var apiErr GenericSwaggerError
	if !errors.As(err, &apiErr) || resp == nil || resp.StatusCode != http.StatusBadRequest {
		return fmt.Errorf("expected HTTP 400 for invalid schedule, got %v", err)
	}
	if !strings.Contains(string(apiErr.Body()), message) {
		return fmt.Errorf("expected validation error containing %q, got %s", message, apiErr.Body())
	}
	after, err := f.read(ctx)
	if err != nil {
		return err
	}
	if after != before {
		return fmt.Errorf("rejected update changed settings from %+v to %+v", before, after)
	}
	return nil
}

func (f *workspaceDestroySettingsTestResources) disable(ctx context.Context) error {
	result, _, err := f.client.WorkspaceApi.DisableIacmWorkspaceDestroySettings(ctx, f.account, f.org, f.project, f.id, "terraform")
	if err != nil {
		return err
	}
	if result.Status == "" {
		return errors.New("missing DELETE status")
	}
	state, err := f.read(ctx)
	if err != nil {
		return err
	}
	if state.Enabled || state.Source != "disabled" {
		return fmt.Errorf("expected disabled workspace TTL, got %+v", state)
	}
	f.active = false
	return nil
}
