// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package handoff_test

import (
	"context"
	stderrors "errors"
	"strings"

	agentlib "github.com/bborbe/agent"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/bborbe/defect-diagnoser-agent/pkg/handoff"
)

// fakeWriter is a hand-written VaultWriter fake.
type fakeWriter struct {
	files          map[string][]byte
	writeCalls     int
	existsCalls    int
	writtenPath    string
	writtenContent []byte
	failWrite      error
	failExists     error
}

func newFakeWriter() *fakeWriter {
	return &fakeWriter{files: map[string][]byte{}}
}

func (f *fakeWriter) Exists(_ context.Context, path string) (bool, error) {
	f.existsCalls++
	if f.failExists != nil {
		return false, f.failExists
	}
	_, ok := f.files[path]
	return ok, nil
}

func (f *fakeWriter) Write(_ context.Context, path string, content []byte) error {
	f.writeCalls++
	if f.failWrite != nil {
		return f.failWrite
	}
	f.writtenPath = path
	f.writtenContent = content
	f.files[path] = content
	return nil
}

// fakeStep is a hand-written agentlib.Step fake.
type fakeStep struct {
	name      string
	result    *agentlib.Result
	err       error
	shouldRun bool
	runCalls  int
}

func (s *fakeStep) Name() string { return s.name }

func (s *fakeStep) ShouldRun(
	_ context.Context,
	_ *agentlib.Markdown,
) (bool, error) {
	return s.shouldRun, nil
}

func (s *fakeStep) Run(
	_ context.Context,
	_ *agentlib.Markdown,
) (*agentlib.Result, error) {
	s.runCalls++
	return s.result, s.err
}

// expectPrefixed asserts every line of message starts with "> ".
func expectPrefixed(message string) {
	for _, line := range strings.Split(message, "\n") {
		Expect(strings.HasPrefix(line, "> ")).To(BeTrue(), "line %q not prefixed", line)
	}
}

var _ = Describe("handoff NewStep", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	It("delegates Name and ShouldRun to the inner step", func() {
		inner := &fakeStep{name: "ai_review", shouldRun: true}
		wrapper := handoff.NewStep(inner, newFakeWriter())
		Expect(wrapper.Name()).To(Equal("ai_review"))
		shouldRun, err := wrapper.ShouldRun(ctx, parseDoc(stage1Doc))
		Expect(err).NotTo(HaveOccurred())
		Expect(shouldRun).To(BeTrue())
	})

	It("writes the stage-2 task once on Done with NextPhase done", func() {
		md := parseDoc(stage1Doc)
		writer := newFakeWriter()
		inner := &fakeStep{
			name:   "ai_review",
			result: &agentlib.Result{Status: agentlib.AgentStatusDone, NextPhase: "done"},
		}
		wrapper := handoff.NewStep(inner, writer)

		result, err := wrapper.Run(ctx, md)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Status).To(Equal(agentlib.AgentStatusDone))
		Expect(writer.writeCalls).To(Equal(1))
		Expect(writer.writtenPath).To(Equal("25 Tasks/Defect Spec defect-1.md"))

		task, buildErr := handoff.BuildTask(ctx, md)
		Expect(buildErr).NotTo(HaveOccurred())
		Expect(string(writer.writtenContent)).To(Equal(string(handoff.RenderTask(task))))
	})

	It("writes nothing on a second run when the stage-2 task already exists", func() {
		md := parseDoc(stage1Doc)
		writer := newFakeWriter()
		inner := &fakeStep{
			name:   "ai_review",
			result: &agentlib.Result{Status: agentlib.AgentStatusDone, NextPhase: "done"},
		}
		wrapper := handoff.NewStep(inner, writer)

		_, err := wrapper.Run(ctx, md)
		Expect(err).NotTo(HaveOccurred())
		_, err = wrapper.Run(ctx, md)
		Expect(err).NotTo(HaveOccurred())
		Expect(writer.writeCalls).To(Equal(1))
		Expect(writer.existsCalls).To(Equal(2))
	})

	It("returns failed with a prefixed message when the write fails", func() {
		md := parseDoc(stage1Doc)
		writer := newFakeWriter()
		writer.failWrite = stderrors.New("vault unreachable")
		inner := &fakeStep{
			name:   "ai_review",
			result: &agentlib.Result{Status: agentlib.AgentStatusDone, NextPhase: "done"},
		}
		wrapper := handoff.NewStep(inner, writer)

		result, err := wrapper.Run(ctx, md)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Status).To(Equal(agentlib.AgentStatusFailed))
		expectPrefixed(result.Message)
		Expect(result.Message).To(ContainSubstring("vault unreachable"))
	})

	It("returns failed with a prefixed message when the Exists probe fails", func() {
		md := parseDoc(stage1Doc)
		writer := newFakeWriter()
		writer.failExists = stderrors.New("probe exploded")
		inner := &fakeStep{
			name:   "ai_review",
			result: &agentlib.Result{Status: agentlib.AgentStatusDone, NextPhase: "done"},
		}
		wrapper := handoff.NewStep(inner, writer)

		result, err := wrapper.Run(ctx, md)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Status).To(Equal(agentlib.AgentStatusFailed))
		expectPrefixed(result.Message)
		Expect(result.Message).To(ContainSubstring("probe exploded"))
		Expect(writer.writeCalls).To(Equal(0))
	})

	It("returns failed when BuildTask fails on a missing head_sha", func() {
		doc := strings.Replace(stage1Doc, "head_sha: abc123\n", "", 1)
		md := parseDoc(doc)
		writer := newFakeWriter()
		inner := &fakeStep{
			name:   "ai_review",
			result: &agentlib.Result{Status: agentlib.AgentStatusDone, NextPhase: "done"},
		}
		wrapper := handoff.NewStep(inner, writer)

		result, err := wrapper.Run(ctx, md)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Status).To(Equal(agentlib.AgentStatusFailed))
		expectPrefixed(result.Message)
		Expect(result.Message).To(ContainSubstring("head_sha"))
		Expect(writer.existsCalls).To(Equal(0))
		Expect(writer.writeCalls).To(Equal(0))
	})

	DescribeTable("passes through non-completing results without calling the writer",
		func(result *agentlib.Result) {
			writer := newFakeWriter()
			inner := &fakeStep{name: "ai_review", result: result}
			wrapper := handoff.NewStep(inner, writer)

			actual, err := wrapper.Run(ctx, parseDoc(stage1Doc))
			Expect(err).NotTo(HaveOccurred())
			Expect(actual).To(BeIdenticalTo(result))
			Expect(writer.existsCalls).To(Equal(0))
			Expect(writer.writeCalls).To(Equal(0))
		},
		Entry("NeedsInput",
			&agentlib.Result{Status: agentlib.AgentStatusNeedsInput, Message: "need input"}),
		Entry("Failed",
			&agentlib.Result{Status: agentlib.AgentStatusFailed, Message: "failed"}),
		Entry("Done with a non-done NextPhase",
			&agentlib.Result{Status: agentlib.AgentStatusDone, NextPhase: "execution"}),
		Entry("Done with an empty NextPhase",
			&agentlib.Result{Status: agentlib.AgentStatusDone}),
	)

	It("propagates an inner error and nil result", func() {
		writer := newFakeWriter()
		inner := &fakeStep{name: "ai_review", err: stderrors.New("inner boom")}
		wrapper := handoff.NewStep(inner, writer)

		result, err := wrapper.Run(ctx, parseDoc(stage1Doc))
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("inner boom"))
		Expect(result).To(BeNil())
		Expect(writer.writeCalls).To(Equal(0))
	})

	It("propagates a nil result without calling the writer", func() {
		writer := newFakeWriter()
		inner := &fakeStep{name: "ai_review", result: nil}
		wrapper := handoff.NewStep(inner, writer)

		result, err := wrapper.Run(ctx, parseDoc(stage1Doc))
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(BeNil())
		Expect(writer.writeCalls).To(Equal(0))
	})
})
