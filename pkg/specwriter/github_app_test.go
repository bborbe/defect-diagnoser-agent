// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package specwriter_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	stderrors "errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	libtime "github.com/bborbe/time"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/defect-diagnoser-agent/pkg/specwriter"
)

const (
	testAppID          = "12345"
	testInstallationID = "67890"
	testAccessToken    = "ghs_test_token"
	testRepo           = "bborbe/foo"
	testTokenPath      = "/app/installations/" + testInstallationID + "/access_tokens"
)

type handlerFunc func(w http.ResponseWriter, r *http.Request, body []byte)

type recordedRequest struct {
	method string
	path   string
	query  string
	header http.Header
	body   []byte
}

type githubTestServer struct {
	server   *httptest.Server
	mu       sync.Mutex
	requests []recordedRequest
	handler  handlerFunc
}

func newGitHubTestServer(handler handlerFunc) *githubTestServer {
	s := &githubTestServer{handler: handler}
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		s.mu.Lock()
		s.requests = append(s.requests, recordedRequest{
			method: r.Method,
			path:   r.URL.Path,
			query:  r.URL.RawQuery,
			header: r.Header.Clone(),
			body:   body,
		})
		s.mu.Unlock()
		s.handler(w, r, body)
	}))
	return s
}

func (s *githubTestServer) Close() { s.server.Close() }

func (s *githubTestServer) URL() string { return s.server.URL }

func (s *githubTestServer) Client() *http.Client { return s.server.Client() }

func (s *githubTestServer) Requests() []recordedRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]recordedRequest, len(s.requests))
	copy(out, s.requests)
	return out
}

var (
	keyOnce sync.Once
	rsaKey  *rsa.PrivateKey
	pkcs1   string
	pkcs8   string
)

func keyMaterial() (*rsa.PrivateKey, string, string) {
	keyOnce.Do(func() {
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		Expect(err).NotTo(HaveOccurred())
		rsaKey = key
		pkcs1 = string(pem.EncodeToMemory(&pem.Block{
			Type:  "RSA PRIVATE KEY",
			Bytes: x509.MarshalPKCS1PrivateKey(key),
		}))
		encoded, err := x509.MarshalPKCS8PrivateKey(key)
		Expect(err).NotTo(HaveOccurred())
		pkcs8 = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded}))
	})
	return rsaKey, pkcs1, pkcs8
}

func githubEnv() map[string]string {
	_, pkcs1PEM, _ := keyMaterial()
	return map[string]string{
		specwriter.EnvGitHubAppID:             testAppID,
		specwriter.EnvGitHubAppInstallationID: testInstallationID,
		specwriter.EnvGitHubAppPEM:            pkcs1PEM,
	}
}

func newTestClient(env map[string]string, server *githubTestServer) specwriter.GitHubClient {
	return newTestClientWithClock(env, server, libtime.NewCurrentDateTime())
}

func newTestClientWithClock(
	env map[string]string,
	server *githubTestServer,
	clock libtime.CurrentDateTimeGetter,
) specwriter.GitHubClient {
	return specwriter.NewGitHubAppClientForTest(env, server.URL(), server.Client(), clock)
}

func unexpectedHandler(w http.ResponseWriter, r *http.Request, _ []byte) {
	http.Error(w, "unexpected request "+r.Method+" "+r.URL.Path, http.StatusTeapot)
}

func writeJSONResponse(w http.ResponseWriter, status int, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func requireAPIHeaders(w http.ResponseWriter, r *http.Request, wantAccept string) bool {
	if r.Header.Get("Authorization") != "Bearer "+testAccessToken {
		http.Error(w, "unexpected authorization", http.StatusUnauthorized)
		return false
	}
	if r.Header.Get("Accept") != wantAccept {
		http.Error(w, "unexpected accept "+r.Header.Get("Accept"), http.StatusBadRequest)
		return false
	}
	if r.Header.Get("X-GitHub-Api-Version") != "2022-11-28" {
		http.Error(w, "unexpected api version", http.StatusBadRequest)
		return false
	}
	return true
}

func handleTokenExchange(w http.ResponseWriter, r *http.Request, key *rsa.PrivateKey) {
	if r.Method != http.MethodPost || r.URL.Path != testTokenPath {
		http.Error(w, "unexpected token request", http.StatusNotFound)
		return
	}
	if r.Header.Get("Accept") != "application/vnd.github+json" {
		http.Error(w, "unexpected accept", http.StatusBadRequest)
		return
	}
	if r.Header.Get("X-GitHub-Api-Version") != "2022-11-28" {
		http.Error(w, "unexpected api version", http.StatusBadRequest)
		return
	}
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") {
		http.Error(w, "missing bearer", http.StatusUnauthorized)
		return
	}
	if err := validateJWT(strings.TrimPrefix(auth, "Bearer "), key); err != nil {
		http.Error(w, "invalid jwt: "+err.Error(), http.StatusUnauthorized)
		return
	}
	writeJSONResponse(w, http.StatusCreated, map[string]string{
		"token":      testAccessToken,
		"expires_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
	})
}

func validateJWT(token string, key *rsa.PrivateKey) error {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return stderrors.New("jwt must have three parts")
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return err
	}
	var header map[string]string
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return err
	}
	if header["alg"] != "RS256" || header["typ"] != "JWT" {
		return stderrors.New("unexpected jwt header")
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return err
	}
	var payload struct {
		Iss string `json:"iss"`
		Iat int64  `json:"iat"`
		Exp int64  `json:"exp"`
	}
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return err
	}
	if payload.Iss != testAppID {
		return stderrors.New("unexpected iss")
	}
	if payload.Exp-payload.Iat != 600 {
		return stderrors.New("unexpected jwt lifetime")
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return err
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	return rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, digest[:], signature)
}

func withToken(key *rsa.PrivateKey, next handlerFunc) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request, body []byte) {
		if r.Method == http.MethodPost && r.URL.Path == testTokenPath {
			handleTokenExchange(w, r, key)
			return
		}
		next(w, r, body)
	}
}

func assertMissingCredentialError(err error, envKey string) {
	ExpectWithOffset(1, err).To(HaveOccurred())
	ExpectWithOffset(1, err.Error()).To(ContainSubstring(envKey + " is required"))
}

var _ = Describe("GitHub App client credentials", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	DescribeTable("a missing credential fails before any HTTP request",
		func(envKey string) {
			server := newGitHubTestServer(unexpectedHandler)
			DeferCleanup(server.Close)
			env := githubEnv()
			delete(env, envKey)
			client := newTestClient(env, server)
			_, err := client.FileAtRef(ctx, testRepo, "abc123", "pkg/x/y.go")
			assertMissingCredentialError(err, envKey)
			Expect(server.Requests()).To(BeEmpty())
		},
		Entry("missing app id", specwriter.EnvGitHubAppID),
		Entry("missing installation id", specwriter.EnvGitHubAppInstallationID),
		Entry("missing pem", specwriter.EnvGitHubAppPEM),
	)

	It("fails every method with missing credentials before any HTTP request", func() {
		server := newGitHubTestServer(unexpectedHandler)
		DeferCleanup(server.Close)
		env := githubEnv()
		delete(env, specwriter.EnvGitHubAppID)
		client := newTestClient(env, server)

		_, err := client.FileAtRef(ctx, testRepo, "abc123", "pkg/x/y.go")
		assertMissingCredentialError(err, specwriter.EnvGitHubAppID)
		_, err = client.DefaultBranch(ctx, testRepo)
		assertMissingCredentialError(err, specwriter.EnvGitHubAppID)
		err = client.EnsureBranch(ctx, testRepo, "master", "defect-spec/x")
		assertMissingCredentialError(err, specwriter.EnvGitHubAppID)
		err = client.CommitFile(
			ctx, testRepo, "defect-spec/x", "specs/in-progress/bug-x.md", []byte("x"), "msg",
		)
		assertMissingCredentialError(err, specwriter.EnvGitHubAppID)
		_, err = client.CreateDraftPR(ctx, specwriter.DraftPRRequest{Repo: testRepo})
		assertMissingCredentialError(err, specwriter.EnvGitHubAppID)
		_, err = client.FindOpenPR(ctx, testRepo, "defect-spec/x")
		assertMissingCredentialError(err, specwriter.EnvGitHubAppID)
		Expect(server.Requests()).To(BeEmpty())
	})

	It("fails loudly on an invalid PEM without an HTTP request", func() {
		server := newGitHubTestServer(unexpectedHandler)
		DeferCleanup(server.Close)
		env := githubEnv()
		env[specwriter.EnvGitHubAppPEM] = "not a pem"
		client := newTestClient(env, server)
		_, err := client.DefaultBranch(ctx, testRepo)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring(specwriter.EnvGitHubAppPEM))
		Expect(server.Requests()).To(BeEmpty())
	})

	It("accepts a PKCS8-encoded RSA key", func() {
		key, _, pkcs8PEM := keyMaterial()
		server := newGitHubTestServer(withToken(key, func(
			w http.ResponseWriter, r *http.Request, _ []byte,
		) {
			if !requireAPIHeaders(w, r, "application/vnd.github+json") {
				return
			}
			writeJSONResponse(w, http.StatusOK, map[string]string{"default_branch": "master"})
		}))
		DeferCleanup(server.Close)
		env := githubEnv()
		env[specwriter.EnvGitHubAppPEM] = pkcs8PEM
		client := newTestClient(env, server)
		branch, err := client.DefaultBranch(ctx, testRepo)
		Expect(err).NotTo(HaveOccurred())
		Expect(branch).To(Equal("master"))
	})

	It("returns an error when the token exchange fails", func() {
		server := newGitHubTestServer(func(w http.ResponseWriter, r *http.Request, _ []byte) {
			if r.Method == http.MethodPost && r.URL.Path == testTokenPath {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"message":"Bad credentials"}`))
				return
			}
			unexpectedHandler(w, r, nil)
		})
		DeferCleanup(server.Close)
		client := newTestClient(githubEnv(), server)
		_, err := client.DefaultBranch(ctx, testRepo)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("401"))
		Expect(server.Requests()).To(HaveLen(1))
	})
})

var _ = Describe("GitHub App client API operations", func() {
	var (
		ctx context.Context
		key *rsa.PrivateKey
	)

	BeforeEach(func() {
		ctx = context.Background()
		key, _, _ = keyMaterial()
	})

	It("caches the installation token across calls", func() {
		server := newGitHubTestServer(withToken(key, func(
			w http.ResponseWriter, r *http.Request, _ []byte,
		) {
			if !requireAPIHeaders(w, r, "application/vnd.github+json") {
				return
			}
			writeJSONResponse(w, http.StatusOK, map[string]string{"default_branch": "master"})
		}))
		DeferCleanup(server.Close)
		client := newTestClient(githubEnv(), server)

		for range 2 {
			branch, err := client.DefaultBranch(ctx, testRepo)
			Expect(err).NotTo(HaveOccurred())
			Expect(branch).To(Equal("master"))
		}
		reqs := server.Requests()
		Expect(reqs).To(HaveLen(3))
		tokenRequests := 0
		for _, req := range reqs {
			if req.path == testTokenPath {
				tokenRequests++
			}
		}
		Expect(tokenRequests).To(Equal(1))
	})

	It("re-exchanges the installation token once the injected clock passes expiry", func() {
		server := newGitHubTestServer(withToken(key, func(
			w http.ResponseWriter, r *http.Request, _ []byte,
		) {
			if !requireAPIHeaders(w, r, "application/vnd.github+json") {
				return
			}
			writeJSONResponse(w, http.StatusOK, map[string]string{"default_branch": "master"})
		}))
		DeferCleanup(server.Close)
		clock := libtime.NewCurrentDateTime()
		client := newTestClientWithClock(githubEnv(), server, clock)

		_, err := client.DefaultBranch(ctx, testRepo)
		Expect(err).NotTo(HaveOccurred())

		clock.SetNow(libtime.DateTime(time.Now().Add(2 * time.Hour)))

		_, err = client.DefaultBranch(ctx, testRepo)
		Expect(err).NotTo(HaveOccurred())

		tokenRequests := 0
		for _, req := range server.Requests() {
			if req.path == testTokenPath {
				tokenRequests++
			}
		}
		Expect(tokenRequests).To(Equal(2))
	})

	It("reads a file at ref as raw bytes after exchanging the JWT", func() {
		content := []byte("line one\nline two\nline three\n")
		server := newGitHubTestServer(withToken(key, func(
			w http.ResponseWriter, r *http.Request, _ []byte,
		) {
			if r.Method != http.MethodGet ||
				r.URL.Path != "/repos/"+testRepo+"/contents/pkg/x/y.go" {
				unexpectedHandler(w, r, nil)
				return
			}
			if !requireAPIHeaders(w, r, "application/vnd.github.raw+json") {
				return
			}
			if r.URL.Query().Get("ref") != "abc123def" {
				http.Error(w, "unexpected ref", http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(content)
		}))
		DeferCleanup(server.Close)
		client := newTestClient(githubEnv(), server)

		got, err := client.FileAtRef(ctx, testRepo, "abc123def", "pkg/x/y.go")
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal(content))

		reqs := server.Requests()
		Expect(reqs).To(HaveLen(2))
		Expect(reqs[0].method).To(Equal(http.MethodPost))
		Expect(reqs[0].path).To(Equal(testTokenPath))
		Expect(reqs[0].header.Get("Accept")).To(Equal("application/vnd.github+json"))
		Expect(reqs[0].header.Get("Authorization")).To(HavePrefix("Bearer "))
		Expect(reqs[1].method).To(Equal(http.MethodGet))
		Expect(reqs[1].path).To(Equal("/repos/bborbe/foo/contents/pkg/x/y.go"))
		Expect(reqs[1].query).To(Equal("ref=abc123def"))
		Expect(reqs[1].header.Get("Accept")).To(Equal("application/vnd.github.raw+json"))
		Expect(reqs[1].header.Get("Authorization")).To(Equal("Bearer " + testAccessToken))
		Expect(reqs[1].header.Get("X-GitHub-Api-Version")).To(Equal("2022-11-28"))
	})

	It("strips a github.com/ prefix from the repo in the REST path", func() {
		content := []byte("line one\n")
		server := newGitHubTestServer(withToken(key, func(
			w http.ResponseWriter, r *http.Request, _ []byte,
		) {
			if r.Method != http.MethodGet ||
				r.URL.Path != "/repos/"+testRepo+"/contents/pkg/x/y.go" {
				unexpectedHandler(w, r, nil)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(content)
		}))
		DeferCleanup(server.Close)
		client := newTestClient(githubEnv(), server)

		got, err := client.FileAtRef(ctx, "github.com/"+testRepo, "abc123def", "pkg/x/y.go")
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal(content))
		reqs := server.Requests()
		Expect(reqs[len(reqs)-1].path).To(Equal("/repos/" + testRepo + "/contents/pkg/x/y.go"))
	})

	It("returns a status error naming method, path and status for FileAtRef", func() {
		server := newGitHubTestServer(withToken(key, func(
			w http.ResponseWriter, r *http.Request, _ []byte,
		) {
			if !requireAPIHeaders(w, r, "application/vnd.github.raw+json") {
				return
			}
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Not Found"}`))
		}))
		DeferCleanup(server.Close)
		client := newTestClient(githubEnv(), server)
		_, err := client.FileAtRef(ctx, testRepo, "abc123", "pkg/x/y.go")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("GET"))
		Expect(err.Error()).To(ContainSubstring("/repos/bborbe/foo/contents/pkg/x/y.go"))
		Expect(err.Error()).To(ContainSubstring("404"))
	})

	It("returns the repo default branch", func() {
		server := newGitHubTestServer(withToken(key, func(
			w http.ResponseWriter, r *http.Request, _ []byte,
		) {
			if r.Method != http.MethodGet || r.URL.Path != "/repos/"+testRepo {
				unexpectedHandler(w, r, nil)
				return
			}
			if !requireAPIHeaders(w, r, "application/vnd.github+json") {
				return
			}
			writeJSONResponse(w, http.StatusOK, map[string]string{"default_branch": "master"})
		}))
		DeferCleanup(server.Close)
		client := newTestClient(githubEnv(), server)
		branch, err := client.DefaultBranch(ctx, testRepo)
		Expect(err).NotTo(HaveOccurred())
		Expect(branch).To(Equal("master"))
	})

	It("creates the branch ref when the branch lookup is 404", func() {
		server := newGitHubTestServer(withToken(key, func(
			w http.ResponseWriter, r *http.Request, body []byte,
		) {
			switch {
			case r.Method == http.MethodGet &&
				r.URL.Path == "/repos/"+testRepo+"/git/ref/heads/master":
				if !requireAPIHeaders(w, r, "application/vnd.github+json") {
					return
				}
				writeJSONResponse(w, http.StatusOK, map[string]any{
					"object": map[string]string{"sha": "abc123"},
				})
			case r.Method == http.MethodGet &&
				r.URL.Path == "/repos/"+testRepo+"/git/ref/heads/defect-spec/foo":
				if !requireAPIHeaders(w, r, "application/vnd.github+json") {
					return
				}
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"message":"Not Found"}`))
			case r.Method == http.MethodPost && r.URL.Path == "/repos/"+testRepo+"/git/refs":
				if !requireAPIHeaders(w, r, "application/vnd.github+json") {
					return
				}
				if r.Header.Get("Content-Type") != "application/json" {
					http.Error(w, "unexpected content-type", http.StatusBadRequest)
					return
				}
				var payload map[string]string
				if err := json.Unmarshal(body, &payload); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				if payload["ref"] != "refs/heads/defect-spec/foo" ||
					payload["sha"] != "abc123" {
					http.Error(w, "unexpected payload", http.StatusBadRequest)
					return
				}
				writeJSONResponse(w, http.StatusCreated, map[string]string{
					"ref": "refs/heads/defect-spec/foo",
				})
			default:
				unexpectedHandler(w, r, body)
			}
		}))
		DeferCleanup(server.Close)
		client := newTestClient(githubEnv(), server)
		err := client.EnsureBranch(ctx, testRepo, "master", "defect-spec/foo")
		Expect(err).NotTo(HaveOccurred())

		reqs := server.Requests()
		Expect(reqs).To(HaveLen(4))
		Expect(reqs[1].path).To(Equal("/repos/bborbe/foo/git/ref/heads/master"))
		Expect(reqs[2].path).To(Equal("/repos/bborbe/foo/git/ref/heads/defect-spec/foo"))
		Expect(reqs[3].method).To(Equal(http.MethodPost))
		Expect(reqs[3].path).To(Equal("/repos/bborbe/foo/git/refs"))
	})

	It("is a no-op when the branch already exists", func() {
		server := newGitHubTestServer(withToken(key, func(
			w http.ResponseWriter, r *http.Request, body []byte,
		) {
			if r.Method != http.MethodGet {
				unexpectedHandler(w, r, body)
				return
			}
			if !requireAPIHeaders(w, r, "application/vnd.github+json") {
				return
			}
			if strings.HasSuffix(r.URL.Path, "/heads/master") {
				writeJSONResponse(w, http.StatusOK, map[string]any{
					"object": map[string]string{"sha": "abc123"},
				})
				return
			}
			if strings.HasSuffix(r.URL.Path, "/heads/defect-spec/foo") {
				writeJSONResponse(w, http.StatusOK, map[string]any{
					"object": map[string]string{"sha": "def456"},
				})
				return
			}
			unexpectedHandler(w, r, body)
		}))
		DeferCleanup(server.Close)
		client := newTestClient(githubEnv(), server)
		err := client.EnsureBranch(ctx, testRepo, "master", "defect-spec/foo")
		Expect(err).NotTo(HaveOccurred())
		Expect(server.Requests()).To(HaveLen(3))
	})

	It("skips the PUT when the file at the branch has identical content", func() {
		content := []byte("---\nstatus: approved\n---\n")
		server := newGitHubTestServer(withToken(key, func(
			w http.ResponseWriter, r *http.Request, body []byte,
		) {
			if r.Method != http.MethodGet ||
				r.URL.Path != "/repos/"+testRepo+"/contents/specs/in-progress/bug-defect-1.md" {
				unexpectedHandler(w, r, body)
				return
			}
			if !requireAPIHeaders(w, r, "application/vnd.github+json") {
				return
			}
			if r.URL.Query().Get("ref") != "defect-spec/defect-1" {
				http.Error(w, "unexpected ref", http.StatusBadRequest)
				return
			}
			writeJSONResponse(w, http.StatusOK, map[string]string{
				"sha":      "filesha",
				"content":  base64.StdEncoding.EncodeToString(content),
				"encoding": "base64",
			})
		}))
		DeferCleanup(server.Close)
		client := newTestClient(githubEnv(), server)
		err := client.CommitFile(
			ctx,
			testRepo,
			"defect-spec/defect-1",
			"specs/in-progress/bug-defect-1.md",
			content,
			"Add defect spec for defect-1",
		)
		Expect(err).NotTo(HaveOccurred())
		reqs := server.Requests()
		Expect(reqs).To(HaveLen(2))
		Expect(reqs[1].method).To(Equal(http.MethodGet))
		Expect(reqs[1].query).To(ContainSubstring("ref=defect-spec%2Fdefect-1"))
	})

	It("sends a PUT with the existing sha when the file differs", func() {
		content := []byte("new content")
		server := newGitHubTestServer(withToken(key, func(
			w http.ResponseWriter, r *http.Request, body []byte,
		) {
			path := "/repos/" + testRepo + "/contents/specs/in-progress/bug-defect-1.md"
			switch {
			case r.Method == http.MethodGet && r.URL.Path == path:
				if !requireAPIHeaders(w, r, "application/vnd.github+json") {
					return
				}
				writeJSONResponse(w, http.StatusOK, map[string]string{
					"sha":     "filesha",
					"content": base64.StdEncoding.EncodeToString([]byte("old content")),
				})
			case r.Method == http.MethodPut && r.URL.Path == path:
				if !requireAPIHeaders(w, r, "application/vnd.github+json") {
					return
				}
				if r.Header.Get("Content-Type") != "application/json" ||
					r.URL.RawQuery != "" {
					http.Error(w, "unexpected request shape", http.StatusBadRequest)
					return
				}
				var payload map[string]string
				if err := json.Unmarshal(body, &payload); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				if payload["message"] != "Add defect spec for defect-1" ||
					payload["content"] != base64.StdEncoding.EncodeToString(content) ||
					payload["branch"] != "defect-spec/defect-1" ||
					payload["sha"] != "filesha" {
					http.Error(w, "unexpected payload", http.StatusBadRequest)
					return
				}
				writeJSONResponse(w, http.StatusCreated, map[string]string{"sha": "newsha"})
			default:
				unexpectedHandler(w, r, body)
			}
		}))
		DeferCleanup(server.Close)
		client := newTestClient(githubEnv(), server)
		err := client.CommitFile(
			ctx,
			testRepo,
			"defect-spec/defect-1",
			"specs/in-progress/bug-defect-1.md",
			content,
			"Add defect spec for defect-1",
		)
		Expect(err).NotTo(HaveOccurred())
		reqs := server.Requests()
		Expect(reqs).To(HaveLen(3))
		Expect(reqs[2].method).To(Equal(http.MethodPut))
		var payload map[string]string
		Expect(json.Unmarshal(reqs[2].body, &payload)).To(Succeed())
		Expect(payload["sha"]).To(Equal("filesha"))
	})

	It("sends a PUT without a sha when the file does not exist yet", func() {
		content := []byte("brand new")
		server := newGitHubTestServer(withToken(key, func(
			w http.ResponseWriter, r *http.Request, body []byte,
		) {
			path := "/repos/" + testRepo + "/contents/specs/in-progress/bug-defect-1.md"
			switch {
			case r.Method == http.MethodGet && r.URL.Path == path:
				if !requireAPIHeaders(w, r, "application/vnd.github+json") {
					return
				}
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"message":"Not Found"}`))
			case r.Method == http.MethodPut && r.URL.Path == path:
				if !requireAPIHeaders(w, r, "application/vnd.github+json") {
					return
				}
				var payload map[string]string
				if err := json.Unmarshal(body, &payload); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				if _, ok := payload["sha"]; ok {
					http.Error(w, "unexpected sha", http.StatusBadRequest)
					return
				}
				writeJSONResponse(w, http.StatusCreated, map[string]string{"sha": "newsha"})
			default:
				unexpectedHandler(w, r, body)
			}
		}))
		DeferCleanup(server.Close)
		client := newTestClient(githubEnv(), server)
		err := client.CommitFile(
			ctx,
			testRepo,
			"defect-spec/defect-1",
			"specs/in-progress/bug-defect-1.md",
			content,
			"Add defect spec for defect-1",
		)
		Expect(err).NotTo(HaveOccurred())
		reqs := server.Requests()
		Expect(reqs).To(HaveLen(3))
		var payload map[string]string
		Expect(json.Unmarshal(reqs[2].body, &payload)).To(Succeed())
		Expect(payload).NotTo(HaveKey("sha"))
	})

	It("returns an error when the contents lookup fails", func() {
		server := newGitHubTestServer(withToken(key, func(
			w http.ResponseWriter, r *http.Request, _ []byte,
		) {
			if !requireAPIHeaders(w, r, "application/vnd.github+json") {
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"message":"boom"}`))
		}))
		DeferCleanup(server.Close)
		client := newTestClient(githubEnv(), server)
		err := client.CommitFile(
			ctx,
			testRepo,
			"defect-spec/defect-1",
			"specs/in-progress/bug-defect-1.md",
			[]byte("x"),
			"msg",
		)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("GET"))
		Expect(err.Error()).To(ContainSubstring("500"))
		Expect(server.Requests()).To(HaveLen(2))
	})

	It("opens a draft PR and returns its html_url", func() {
		server := newGitHubTestServer(withToken(key, func(
			w http.ResponseWriter, r *http.Request, body []byte,
		) {
			if r.Method != http.MethodPost || r.URL.Path != "/repos/"+testRepo+"/pulls" {
				unexpectedHandler(w, r, body)
				return
			}
			if !requireAPIHeaders(w, r, "application/vnd.github+json") {
				return
			}
			if r.Header.Get("Content-Type") != "application/json" {
				http.Error(w, "unexpected content-type", http.StatusBadRequest)
				return
			}
			var payload map[string]any
			if err := json.Unmarshal(body, &payload); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if payload["draft"] != true ||
				payload["title"] != "Defect spec defect-1" ||
				payload["head"] != "defect-spec/defect-1" ||
				payload["base"] != "master" ||
				payload["body"] != "body text" {
				http.Error(w, "unexpected payload", http.StatusBadRequest)
				return
			}
			writeJSONResponse(w, http.StatusCreated, map[string]string{
				"html_url": "https://github.com/bborbe/foo/pull/7",
			})
		}))
		DeferCleanup(server.Close)
		client := newTestClient(githubEnv(), server)
		url, err := client.CreateDraftPR(ctx, specwriter.DraftPRRequest{
			Repo:   testRepo,
			Base:   "master",
			Branch: "defect-spec/defect-1",
			Title:  "Defect spec defect-1",
			Body:   "body text",
			Draft:  true,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(url).To(Equal("https://github.com/bborbe/foo/pull/7"))
		reqs := server.Requests()
		Expect(reqs).To(HaveLen(2))
		Expect(reqs[1].method).To(Equal(http.MethodPost))
		Expect(reqs[1].path).To(Equal("/repos/bborbe/foo/pulls"))
	})

	It("maps HTTP 422 from create PR to PullRequestExistsError", func() {
		server := newGitHubTestServer(withToken(key, func(
			w http.ResponseWriter, r *http.Request, _ []byte,
		) {
			if !requireAPIHeaders(w, r, "application/vnd.github+json") {
				return
			}
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"message":"Validation Failed"}`))
		}))
		DeferCleanup(server.Close)
		client := newTestClient(githubEnv(), server)
		_, err := client.CreateDraftPR(ctx, specwriter.DraftPRRequest{
			Repo:   testRepo,
			Base:   "master",
			Branch: "defect-spec/defect-1",
			Title:  "Defect spec defect-1",
			Body:   "body text",
			Draft:  true,
		})
		Expect(err).To(HaveOccurred())
		var exists *specwriter.PullRequestExistsError
		Expect(stderrors.As(err, &exists)).To(BeTrue())
		Expect(exists.Repo).To(Equal(testRepo))
		Expect(exists.Branch).To(Equal("defect-spec/defect-1"))
	})

	It("returns a status error for a non-201 create PR response", func() {
		server := newGitHubTestServer(withToken(key, func(
			w http.ResponseWriter, r *http.Request, _ []byte,
		) {
			if !requireAPIHeaders(w, r, "application/vnd.github+json") {
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"message":"boom"}`))
		}))
		DeferCleanup(server.Close)
		client := newTestClient(githubEnv(), server)
		_, err := client.CreateDraftPR(ctx, specwriter.DraftPRRequest{
			Repo:   testRepo,
			Branch: "defect-spec/defect-1",
		})
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("POST"))
		Expect(err.Error()).To(ContainSubstring("/repos/bborbe/foo/pulls"))
		Expect(err.Error()).To(ContainSubstring("500"))
	})

	It("finds the open PR whose head.ref matches the branch", func() {
		server := newGitHubTestServer(withToken(key, func(
			w http.ResponseWriter, r *http.Request, body []byte,
		) {
			if r.Method != http.MethodGet || r.URL.Path != "/repos/"+testRepo+"/pulls" {
				unexpectedHandler(w, r, body)
				return
			}
			if !requireAPIHeaders(w, r, "application/vnd.github+json") {
				return
			}
			if r.URL.Query().Get("state") != "open" ||
				r.URL.Query().Get("head") != "bborbe:defect-spec/defect-1" {
				http.Error(w, "unexpected query", http.StatusBadRequest)
				return
			}
			writeJSONResponse(w, http.StatusOK, []map[string]any{
				{
					"html_url": "https://github.com/bborbe/foo/pull/1",
					"head":     map[string]string{"ref": "defect-spec/other"},
				},
				{
					"html_url": "https://github.com/bborbe/foo/pull/2",
					"head":     map[string]string{"ref": "defect-spec/defect-1"},
				},
			})
		}))
		DeferCleanup(server.Close)
		client := newTestClient(githubEnv(), server)
		url, err := client.FindOpenPR(ctx, testRepo, "defect-spec/defect-1")
		Expect(err).NotTo(HaveOccurred())
		Expect(url).To(Equal("https://github.com/bborbe/foo/pull/2"))
		reqs := server.Requests()
		Expect(reqs).To(HaveLen(2))
		Expect(reqs[1].query).To(ContainSubstring("state=open"))
		Expect(reqs[1].query).To(ContainSubstring("head=bborbe%3Adefect-spec%2Fdefect-1"))
	})

	It("returns an empty string when no open PR matches", func() {
		server := newGitHubTestServer(withToken(key, func(
			w http.ResponseWriter, r *http.Request, body []byte,
		) {
			if !requireAPIHeaders(w, r, "application/vnd.github+json") {
				return
			}
			writeJSONResponse(w, http.StatusOK, []map[string]any{})
		}))
		DeferCleanup(server.Close)
		client := newTestClient(githubEnv(), server)
		url, err := client.FindOpenPR(ctx, testRepo, "defect-spec/defect-1")
		Expect(err).NotTo(HaveOccurred())
		Expect(url).To(BeEmpty())
	})

	It("returns an error when the pull request list fails", func() {
		server := newGitHubTestServer(withToken(key, func(
			w http.ResponseWriter, r *http.Request, _ []byte,
		) {
			if !requireAPIHeaders(w, r, "application/vnd.github+json") {
				return
			}
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"message":"upstream"}`))
		}))
		DeferCleanup(server.Close)
		client := newTestClient(githubEnv(), server)
		_, err := client.FindOpenPR(ctx, testRepo, "defect-spec/defect-1")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("GET"))
		Expect(err.Error()).To(ContainSubstring("502"))
	})
})
