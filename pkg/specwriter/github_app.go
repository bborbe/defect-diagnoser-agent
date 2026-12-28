// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package specwriter

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/bborbe/errors"
	libtime "github.com/bborbe/time"
)

const (
	githubAPIBaseURL      = "https://api.github.com"
	githubAPIVersion      = "2022-11-28"
	githubAcceptJSON      = "application/vnd.github+json"
	githubAcceptRaw       = "application/vnd.github.raw+json"
	githubHTTPTimeout     = 30 * time.Second
	tokenRefreshMargin    = 60 * time.Second
	errorBodyPreviewLimit = 512
	jwtLifetime           = 9 * time.Minute
	jwtIssuedSkew         = 60 * time.Second
)

// NewGitHubAppClient constructs a GitHubClient from the GitHub App env map
// (GITHUB_APP_ID, GITHUB_APP_INSTALLATION_ID, GITHUB_APP_PEM). A missing
// credential yields a client whose operations fail with a named error.
func NewGitHubAppClient(
	env map[string]string,
	currentDateTime libtime.CurrentDateTimeGetter,
) GitHubClient {
	return newGitHubAppClient(
		env,
		githubAPIBaseURL,
		&http.Client{Timeout: githubHTTPTimeout},
		currentDateTime,
	)
}

// newGitHubAppClient is the test seam accepting a custom base URL, client and
// clock.
func newGitHubAppClient(
	env map[string]string,
	baseURL string,
	httpClient *http.Client,
	currentDateTime libtime.CurrentDateTimeGetter,
) GitHubClient {
	return &githubAppClient{
		appID:           env[EnvGitHubAppID],
		installationID:  env[EnvGitHubAppInstallationID],
		pemKey:          env[EnvGitHubAppPEM],
		baseURL:         strings.TrimRight(baseURL, "/"),
		httpClient:      httpClient,
		currentDateTime: currentDateTime,
	}
}

type githubAppClient struct {
	appID           string
	installationID  string
	pemKey          string
	baseURL         string
	httpClient      *http.Client
	currentDateTime libtime.CurrentDateTimeGetter

	tokenMu     sync.Mutex
	token       string
	tokenExpiry time.Time
}

// requireCredentials fails loudly before any HTTP call when a credential is
// absent. The error names the missing env var and never echoes a value.
func (c *githubAppClient) requireCredentials(ctx context.Context) error {
	if c.appID == "" {
		return errors.Errorf(ctx, "%s is required", EnvGitHubAppID)
	}
	if c.installationID == "" {
		return errors.Errorf(ctx, "%s is required", EnvGitHubAppInstallationID)
	}
	if c.pemKey == "" {
		return errors.Errorf(ctx, "%s is required", EnvGitHubAppPEM)
	}
	return nil
}

// installationToken exchanges a freshly-signed RS256 JWT for an installation
// access token, caching it until shortly before expiry.
func (c *githubAppClient) installationToken(ctx context.Context) (string, error) {
	if err := c.requireCredentials(ctx); err != nil {
		return "", err
	}
	c.tokenMu.Lock()
	defer c.tokenMu.Unlock()
	if c.token != "" &&
		c.currentDateTime.Now().Time().Add(tokenRefreshMargin).Before(c.tokenExpiry) {
		return c.token, nil
	}
	jwt, err := c.signJWT(ctx)
	if err != nil {
		return "", err
	}
	path := "/app/installations/" + c.installationID + "/access_tokens"
	status, body, err := c.doRequest(ctx, http.MethodPost, path, nil, nil, githubAcceptJSON, jwt)
	if err != nil {
		return "", err
	}
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return "", githubStatusError(ctx, http.MethodPost, path, status, body)
	}
	return c.parseTokenResponse(ctx, body)
}

// parseTokenResponse decodes and caches the installation token response.
// Caller must hold tokenMu.
func (c *githubAppClient) parseTokenResponse(ctx context.Context, body []byte) (string, error) {
	var parsed struct {
		Token     string `json:"token"`
		ExpiresAt string `json:"expires_at"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", errors.Wrapf(ctx, err, "decode installation token response")
	}
	expiresAt, err := time.Parse(time.RFC3339, parsed.ExpiresAt)
	if err != nil {
		return "", errors.Wrapf(ctx, err, "parse installation token expiry")
	}
	if parsed.Token == "" {
		return "", errors.Errorf(ctx, "github installation token response is empty")
	}
	c.token = parsed.Token
	c.tokenExpiry = expiresAt
	return c.token, nil
}

// signJWT builds the RS256 GitHub App JWT.
func (c *githubAppClient) signJWT(ctx context.Context) (string, error) {
	key, err := parsePrivateKey(ctx, c.pemKey)
	if err != nil {
		return "", err
	}
	header, err := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT"})
	if err != nil {
		return "", errors.Wrapf(ctx, err, "marshal jwt header")
	}
	now := c.currentDateTime.Now().Time()
	payload, err := json.Marshal(map[string]any{
		"iss": c.appID,
		"iat": now.Add(-jwtIssuedSkew).Unix(),
		"exp": now.Add(jwtLifetime).Unix(),
	})
	if err != nil {
		return "", errors.Wrapf(ctx, err, "marshal jwt payload")
	}
	encodedHeader := base64.RawURLEncoding.EncodeToString(header)
	encodedPayload := base64.RawURLEncoding.EncodeToString(payload)
	signingInput := encodedHeader + "." + encodedPayload
	digest := sha256.Sum256([]byte(signingInput))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", errors.Wrapf(ctx, err, "sign jwt")
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

// parsePrivateKey parses a PKCS1 RSA key with a PKCS8 fallback.
func parsePrivateKey(ctx context.Context, pemKey string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemKey))
	if block == nil {
		return nil, errors.Errorf(ctx, "%s is not valid PEM", EnvGitHubAppPEM)
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.Wrapf(ctx, err, "parse %s", EnvGitHubAppPEM)
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.Errorf(ctx, "%s is not an RSA private key", EnvGitHubAppPEM)
	}
	return key, nil
}

// request obtains the installation token and performs one API request.
func (c *githubAppClient) request(
	ctx context.Context,
	method, path string,
	query url.Values,
	body any,
	accept string,
) (int, []byte, error) {
	token, err := c.installationToken(ctx)
	if err != nil {
		return 0, nil, err
	}
	return c.doRequest(ctx, method, path, query, body, accept, token)
}

// doRequest performs one HTTP request with the pinned GitHub headers.
func (c *githubAppClient) doRequest(
	ctx context.Context,
	method, path string,
	query url.Values,
	body any,
	accept string,
	bearer string,
) (int, []byte, error) {
	var reader io.Reader
	hasBody := body != nil
	if hasBody {
		payload, err := json.Marshal(body)
		if err != nil {
			return 0, nil, errors.Wrapf(ctx, err, "marshal request body for %s %s", method, path)
		}
		reader = bytes.NewReader(payload)
	}
	endpoint := buildEndpoint(c.baseURL, path, query)
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return 0, nil, errors.Wrapf(ctx, err, "build request %s %s", method, path)
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", githubAPIVersion)
	if hasBody {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, errors.Wrapf(ctx, err, "github %s %s", method, path)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, nil, errors.Wrapf(ctx, err, "read github response %s %s", method, path)
	}
	return resp.StatusCode, data, nil
}

// buildEndpoint escapes each path segment separately so a branch name with a
// slash keeps its slash.
func buildEndpoint(baseURL, path string, query url.Values) string {
	trimmed := strings.Trim(path, "/")
	segments := strings.Split(trimmed, "/")
	escaped := make([]string, 0, len(segments))
	for _, segment := range segments {
		escaped = append(escaped, url.PathEscape(segment))
	}
	endpoint := strings.TrimRight(baseURL, "/") + "/" + strings.Join(escaped, "/")
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	return endpoint
}

// githubStatusError names the method, path and status, with at most a short
// body preview. It never includes request headers or credentials.
func githubStatusError(
	ctx context.Context,
	method, path string,
	status int,
	body []byte,
) error {
	preview := string(body)
	if len(preview) > errorBodyPreviewLimit {
		preview = preview[:errorBodyPreviewLimit]
	}
	if preview == "" {
		return errors.Errorf(ctx, "github %s %s: status %d", method, path, status)
	}
	return errors.Errorf(ctx, "github %s %s: status %d: %s", method, path, status, preview)
}

// FileAtRef reads a file's raw bytes at ref.
func (c *githubAppClient) FileAtRef(
	ctx context.Context,
	repo, ref, path string,
) ([]byte, error) {
	if err := c.requireCredentials(ctx); err != nil {
		return nil, err
	}
	endpointPath := "/repos/" + repoSlug(repo) + "/contents/" + path
	query := url.Values{"ref": []string{ref}}
	status, body, err := c.request(ctx, http.MethodGet, endpointPath, query, nil, githubAcceptRaw)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, githubStatusError(ctx, http.MethodGet, endpointPath, status, body)
	}
	return body, nil
}

// DefaultBranch returns the repo's default branch name.
func (c *githubAppClient) DefaultBranch(ctx context.Context, repo string) (string, error) {
	if err := c.requireCredentials(ctx); err != nil {
		return "", err
	}
	endpointPath := "/repos/" + repoSlug(repo)
	status, body, err := c.request(ctx, http.MethodGet, endpointPath, nil, nil, githubAcceptJSON)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", githubStatusError(ctx, http.MethodGet, endpointPath, status, body)
	}
	var parsed struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", errors.Wrapf(ctx, err, "decode repo response")
	}
	return parsed.DefaultBranch, nil
}

// EnsureBranch creates branch from base when absent; a no-op when present.
func (c *githubAppClient) EnsureBranch(ctx context.Context, repo, base, branch string) error {
	if err := c.requireCredentials(ctx); err != nil {
		return err
	}
	sha, err := c.branchSHA(ctx, repo, base)
	if err != nil {
		return err
	}
	branchPath := "/repos/" + repoSlug(repo) + "/git/ref/heads/" + branch
	status, body, err := c.request(ctx, http.MethodGet, branchPath, nil, nil, githubAcceptJSON)
	if err != nil {
		return err
	}
	switch status {
	case http.StatusOK:
		return nil
	case http.StatusNotFound:
		return c.createBranchRef(ctx, repo, branch, sha)
	default:
		return githubStatusError(ctx, http.MethodGet, branchPath, status, body)
	}
}

// branchSHA reads the commit sha the base ref points at.
func (c *githubAppClient) branchSHA(ctx context.Context, repo, base string) (string, error) {
	basePath := "/repos/" + repoSlug(repo) + "/git/ref/heads/" + base
	status, body, err := c.request(ctx, http.MethodGet, basePath, nil, nil, githubAcceptJSON)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", githubStatusError(ctx, http.MethodGet, basePath, status, body)
	}
	var parsed struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", errors.Wrapf(ctx, err, "decode base ref response")
	}
	if parsed.Object.SHA == "" {
		return "", errors.Errorf(ctx, "base ref %s has no sha", basePath)
	}
	return parsed.Object.SHA, nil
}

// createBranchRef creates refs/heads/<branch> at sha.
func (c *githubAppClient) createBranchRef(
	ctx context.Context,
	repo, branch, sha string,
) error {
	refsPath := "/repos/" + repoSlug(repo) + "/git/refs"
	payload := map[string]string{
		"ref": "refs/heads/" + branch,
		"sha": sha,
	}
	status, body, err := c.request(ctx, http.MethodPost, refsPath, nil, payload, githubAcceptJSON)
	if err != nil {
		return err
	}
	if status != http.StatusCreated {
		return githubStatusError(ctx, http.MethodPost, refsPath, status, body)
	}
	return nil
}

// CommitFile commits content at path on branch; a no-op when identical.
func (c *githubAppClient) CommitFile(
	ctx context.Context,
	repo, branch, path string,
	content []byte,
	message string,
) error {
	if err := c.requireCredentials(ctx); err != nil {
		return err
	}
	contentsPath := "/repos/" + repoSlug(repo) + "/contents/" + path
	query := url.Values{"ref": []string{branch}}
	status, body, err := c.request(ctx, http.MethodGet, contentsPath, query, nil, githubAcceptJSON)
	if err != nil {
		return err
	}
	existingSHA, unchanged, err := parseExistingFile(ctx, status, body, contentsPath, content)
	if err != nil {
		return err
	}
	if unchanged {
		return nil
	}
	payload := map[string]string{
		"message": message,
		"content": base64.StdEncoding.EncodeToString(content),
		"branch":  branch,
	}
	if existingSHA != "" {
		payload["sha"] = existingSHA
	}
	putStatus, putBody, err := c.request(
		ctx,
		http.MethodPut,
		contentsPath,
		nil,
		payload,
		githubAcceptJSON,
	)
	if err != nil {
		return err
	}
	if putStatus != http.StatusOK && putStatus != http.StatusCreated {
		return githubStatusError(ctx, http.MethodPut, contentsPath, putStatus, putBody)
	}
	return nil
}

// parseExistingFile inspects the GET contents response. It returns the existing
// sha and whether the file already carries identical content.
func parseExistingFile(
	ctx context.Context,
	status int,
	body []byte,
	contentsPath string,
	content []byte,
) (string, bool, error) {
	switch status {
	case http.StatusNotFound:
		return "", false, nil
	case http.StatusOK:
		var parsed struct {
			SHA     string `json:"sha"`
			Content string `json:"content"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil {
			return "", false, errors.Wrapf(ctx, err, "decode file response")
		}
		encoded := strings.NewReplacer("\n", "", "\r", "").Replace(parsed.Content)
		decoded, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return "", false, errors.Wrapf(ctx, err, "decode file content")
		}
		return parsed.SHA, bytes.Equal(decoded, content), nil
	default:
		return "", false, githubStatusError(ctx, http.MethodGet, contentsPath, status, body)
	}
}

// CreateDraftPR opens a draft PR; a 422 maps to *PullRequestExistsError.
func (c *githubAppClient) CreateDraftPR(
	ctx context.Context,
	req DraftPRRequest,
) (string, error) {
	if err := c.requireCredentials(ctx); err != nil {
		return "", err
	}
	pullsPath := "/repos/" + repoSlug(req.Repo) + "/pulls"
	payload := map[string]any{
		"title": req.Title,
		"head":  req.Branch,
		"base":  req.Base,
		"body":  req.Body,
		"draft": req.Draft,
	}
	status, body, err := c.request(
		ctx,
		http.MethodPost,
		pullsPath,
		nil,
		payload,
		githubAcceptJSON,
	)
	if err != nil {
		return "", err
	}
	if status == http.StatusUnprocessableEntity {
		return "", &PullRequestExistsError{Repo: req.Repo, Branch: req.Branch}
	}
	if status != http.StatusCreated && status != http.StatusOK {
		return "", githubStatusError(ctx, http.MethodPost, pullsPath, status, body)
	}
	var parsed struct {
		HTMLURL string `json:"html_url"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", errors.Wrapf(ctx, err, "decode pull request response")
	}
	return parsed.HTMLURL, nil
}

// FindOpenPR returns the URL of an open PR for branch, or "" when none.
func (c *githubAppClient) FindOpenPR(
	ctx context.Context,
	repo, branch string,
) (string, error) {
	if err := c.requireCredentials(ctx); err != nil {
		return "", err
	}
	pullsPath := "/repos/" + repoSlug(repo) + "/pulls"
	query := url.Values{
		"state": []string{"open"},
		"head":  []string{repoOwner(repo) + ":" + branch},
	}
	status, body, err := c.request(ctx, http.MethodGet, pullsPath, query, nil, githubAcceptJSON)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", githubStatusError(ctx, http.MethodGet, pullsPath, status, body)
	}
	var parsed []struct {
		HTMLURL string `json:"html_url"`
		Head    struct {
			Ref string `json:"ref"`
		} `json:"head"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", errors.Wrapf(ctx, err, "decode pull requests response")
	}
	for _, pr := range parsed {
		if pr.Head.Ref == branch {
			return pr.HTMLURL, nil
		}
	}
	return "", nil
}

// repoSlug returns the bare "owner/repo" form, stripping a leading
// "github.com/" host prefix when present, so every REST path stays
// /repos/<owner>/<repo>/... for a verdict written in either form.
func repoSlug(repo string) string {
	return strings.TrimPrefix(repo, githubPrefix)
}

// repoOwner extracts the owner from "owner/repo" or "github.com/owner/repo".
func repoOwner(repo string) string {
	parts := strings.Split(repoSlug(repo), "/")
	if len(parts) < 2 {
		return repoSlug(repo)
	}
	return parts[len(parts)-2]
}
