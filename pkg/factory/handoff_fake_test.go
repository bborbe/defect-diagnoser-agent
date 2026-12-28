// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package factory_test

import (
	"context"
)

// fakeVaultWriter is a hand-written handoff.VaultWriter fake.
type fakeVaultWriter struct {
	files          map[string][]byte
	writeCalls     int
	existsCalls    int
	writtenPath    string
	writtenContent []byte
	failWrite      error
	failExists     error
}

// newFakeVaultWriter returns an empty fake writer.
func newFakeVaultWriter() *fakeVaultWriter {
	return &fakeVaultWriter{files: map[string][]byte{}}
}

// Exists reports whether path was previously written through this fake.
func (f *fakeVaultWriter) Exists(_ context.Context, path string) (bool, error) {
	f.existsCalls++
	if f.failExists != nil {
		return false, f.failExists
	}
	_, ok := f.files[path]
	return ok, nil
}

// Write records the content and stores it so a later Exists reports true.
func (f *fakeVaultWriter) Write(_ context.Context, path string, content []byte) error {
	f.writeCalls++
	if f.failWrite != nil {
		return f.failWrite
	}
	f.writtenPath = path
	f.writtenContent = content
	f.files[path] = content
	return nil
}
