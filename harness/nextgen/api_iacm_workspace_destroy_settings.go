package nextgen

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// GetIacmWorkspaceDestroySettings reads the effective workspace TTL configuration.
func (a *WorkspacesApiService) GetIacmWorkspaceDestroySettings(
	ctx context.Context, account, org, project, workspace, provisioner string,
) (IacmWorkspaceDestroySettingsResponse, *http.Response, error) {
	var result IacmWorkspaceDestroySettingsResponse
	resp, err := a.workspaceDestroySettings(ctx, http.MethodGet, account, org, project, workspace, provisioner, nil, &result)
	return result, resp, err
}

// UpsertIacmWorkspaceDestroySettings enables or replaces the workspace TTL schedule.
func (a *WorkspacesApiService) UpsertIacmWorkspaceDestroySettings(
	ctx context.Context, account, org, project, workspace string, body IacmWorkspaceDestroySettingsRequest,
) (IacmWorkspaceDestroySettingsResult, *http.Response, error) {
	var result IacmWorkspaceDestroySettingsResult
	resp, err := a.workspaceDestroySettings(ctx, http.MethodPut, account, org, project, workspace, "", &body, &result)
	return result, resp, err
}

// DisableIacmWorkspaceDestroySettings opts a workspace out of automatic destruction.
func (a *WorkspacesApiService) DisableIacmWorkspaceDestroySettings(
	ctx context.Context, account, org, project, workspace, provisioner string,
) (IacmWorkspaceDestroySettingsResult, *http.Response, error) {
	var result IacmWorkspaceDestroySettingsResult
	resp, err := a.workspaceDestroySettings(ctx, http.MethodDelete, account, org, project, workspace, provisioner, nil, &result)
	return result, resp, err
}

func (a *WorkspacesApiService) workspaceDestroySettings(
	ctx context.Context, method, account, org, project, workspace, provisioner string, body, result any,
) (*http.Response, error) {
	for _, id := range []string{account, org, project, workspace} {
		if id == "" || id == "." || id == ".." || strings.ContainsAny(id, "/\\") {
			return nil, fmt.Errorf("invalid IaCM workspace scope: expected account, organization, project and workspace identifiers")
		}
	}
	endpoint := fmt.Sprintf("%s/iacm/api/orgs/%s/projects/%s/workspaces/%s/ephemeral-config",
		strings.TrimRight(a.client.cfg.BasePath, "/"), url.PathEscape(org), url.PathEscape(project), url.PathEscape(workspace))
	headers := map[string]string{"Harness-Account": account, "Accept": "application/json"}
	addAPIKeyToHeaders(ctx, headers)
	if body != nil {
		headers["Content-Type"] = "application/json"
	}
	query := url.Values{}
	if provisioner != "" {
		query.Set("provisioner", provisioner)
	}
	req, err := a.client.prepareRequest(ctx, endpoint, method, body, headers, query, nil, "", nil)
	if err != nil {
		return nil, err
	}
	resp, err := a.client.callAPI(req)
	if err != nil {
		return resp, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp, fmt.Errorf("read workspace destroy settings: %w", err)
	}
	if resp.StatusCode >= http.StatusMultipleChoices {
		return resp, decodeIacmError(a.client, resp, data)
	}
	// PUT and DELETE may succeed without a result. GET requires a settings payload.
	if (method == http.MethodPut || method == http.MethodDelete) &&
		(resp.StatusCode == http.StatusNoContent || len(bytes.TrimSpace(data)) == 0) {
		return resp, nil
	}
	if err := a.client.decode(result, data, resp.Header.Get("Content-Type")); err != nil {
		return resp, fmt.Errorf("decode workspace destroy settings: %w", err)
	}
	return resp, nil
}
