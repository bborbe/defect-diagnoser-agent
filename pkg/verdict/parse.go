// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package verdict

import (
	"context"

	agentlib "github.com/bborbe/agent"
	"github.com/bborbe/errors"
)

// ParseVerdict parses the ## Verdict section of md into a Verdict. It
// returns an error naming the parse failure when the section is missing,
// has no fenced yaml block, or the yaml does not parse.
func ParseVerdict(ctx context.Context, md *agentlib.Markdown) (Verdict, error) {
	parsed, outcome := extractFields(ctx, md)
	switch outcome {
	case parseOK:
		return newVerdict(parsed), nil
	case parseNoSection:
		return Verdict{}, errors.Errorf(ctx, "verdict section missing")
	case parseNoBlock:
		return Verdict{}, errors.Errorf(ctx, "verdict yaml block missing")
	default:
		return Verdict{}, errors.Errorf(ctx, "verdict yaml does not parse")
	}
}

// ParseFileLine parses "<repo-relative path>:<positive integer>" using the
// same rule as the verdict gate (rule e) and the line guard.
func ParseFileLine(fileLine string) (string, int, bool) {
	return parseFileLine(fileLine)
}
