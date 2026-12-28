// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package handoff_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/defect-diagnoser-agent/pkg/handoff"
)

// capturedRequest records what the git-rest fake saw.
type capturedRequest struct {
	method      string
	escapedPath string
	header      string
	contentType string
	body        string
}

// newVaultServer starts a server that records the request and replies status.
func newVaultServer(status int, captured *capturedRequest) *httptest.Server {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		captured.method = r.Method
		captured.escapedPath = r.URL.EscapedPath()
		captured.header = r.Header.Get("X-Gateway-Initator")
		captured.contentType = r.Header.Get("Content-Type")
		captured.body = string(data)
		w.WriteHeader(status)
	}))
	DeferCleanup(server.Close)
	return server
}

var _ = DescribeTable("VaultWriter Exists status mapping",
	func(status int, expectedExists bool, expectErr bool) {
		captured := &capturedRequest{}
		server := newVaultServer(status, captured)
		client := handoff.NewGitRestVaultClient(server.URL + "/")

		exists, err := client.Exists(
			context.Background(),
			"25 Tasks/Defect Spec defect-1.md",
		)
		Expect(captured.method).To(Equal(http.MethodGet))
		Expect(captured.escapedPath).To(
			Equal("/api/v1/files/25%20Tasks/Defect%20Spec%20defect-1.md"),
		)
		Expect(captured.header).To(Equal("defect-diagnoser-agent"))
		if expectErr {
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("status 500"))
			Expect(exists).To(BeFalse())
			return
		}
		Expect(err).NotTo(HaveOccurred())
		Expect(exists).To(Equal(expectedExists))
	},
	Entry("200 means exists", http.StatusOK, true, false),
	Entry("404 means absent", http.StatusNotFound, false, false),
	Entry("500 is an error", http.StatusInternalServerError, false, true),
)

var _ = Describe("VaultWriter Write", func() {
	It("POSTs the content with the header and content type", func() {
		captured := &capturedRequest{}
		server := newVaultServer(http.StatusOK, captured)
		client := handoff.NewGitRestVaultClient(server.URL)

		err := client.Write(
			context.Background(),
			"25 Tasks/Defect Spec 100%.md",
			[]byte("---\ntask_type: defect-spec\n---\n"),
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(captured.method).To(Equal(http.MethodPost))
		Expect(captured.escapedPath).To(
			Equal("/api/v1/files/25%20Tasks/Defect%20Spec%20100%25.md"),
		)
		Expect(captured.header).To(Equal("defect-diagnoser-agent"))
		Expect(captured.contentType).To(Equal("text/markdown; charset=utf-8"))
		Expect(captured.body).To(Equal("---\ntask_type: defect-spec\n---\n"))
	})

	It("accepts any 2xx status", func() {
		captured := &capturedRequest{}
		server := newVaultServer(http.StatusCreated, captured)
		client := handoff.NewGitRestVaultClient(server.URL)

		Expect(client.Write(context.Background(), "a.md", []byte("x"))).To(Succeed())
	})

	It("errors naming the status on a 500", func() {
		captured := &capturedRequest{}
		server := newVaultServer(http.StatusInternalServerError, captured)
		client := handoff.NewGitRestVaultClient(server.URL)

		err := client.Write(context.Background(), "a.md", []byte("x"))
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("status 500"))
	})
})

var _ = Describe("VaultWriter with an empty base URL", func() {
	It("errors naming GIT_REST_URL on both operations", func() {
		client := handoff.NewGitRestVaultClient("")
		_, err := client.Exists(context.Background(), "a.md")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("GIT_REST_URL"))

		err = client.Write(context.Background(), "a.md", []byte("x"))
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("GIT_REST_URL"))
	})
})
