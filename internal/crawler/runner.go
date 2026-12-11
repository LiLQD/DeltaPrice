package crawler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/LiLQD/DeltaPrice/internal/crawler/gearvn"
	"github.com/LiLQD/DeltaPrice/internal/product"
)

type Result struct {
	URL         string               `json:"url"`
	AttemptedAt time.Time            `json:"attempted_at"`
	Observation *product.Observation `json:"observation,omitempty"`
	Failure     *Failure             `json:"failure,omitempty"`
}
type Summary struct {
	Requested int  `json:"requested"`
	Unique    int  `json:"unique"`
	Succeeded int  `json:"succeeded"`
	Failed    int  `json:"failed"`
	Skipped   int  `json:"skipped"`
	Requests  int  `json:"requests"`
	Stopped   bool `json:"stopped"`
}

// Run emits one result per unique input and always separates failed attempts
// from successful observations. It does not persist or fabricate current state.
func Run(ctx context.Context, f *Fetcher, urls []string, out io.Writer) (summary Summary, runErr error) {
	if len(urls) < 1 || len(urls) > 5 {
		return summary, fmt.Errorf("supply between one and five product URLs")
	}
	summary.Requested = len(urls)
	seen := map[string]bool{}
	var unique []string
	for _, raw := range urls {
		canonical, err := gearvn.ValidateURL(raw)
		if err != nil {
			return summary, err
		}
		if !seen[canonical] {
			seen[canonical] = true
			unique = append(unique, canonical)
		}
	}
	summary.Unique = len(unique)
	ctx, cancel := context.WithTimeout(ctx, f.config.RunTimeout)
	defer cancel()
	defer func() { summary.Requests = f.requests }()
	body, _, err := f.get(ctx, gearvn.Origin+"/robots.txt")
	if err != nil {
		summary.Skipped = len(unique)
		summary.Stopped = true
		return summary, fmt.Errorf("fetch robots policy: %w", err)
	}
	policy, err := gearvn.ParsePolicy(string(body))
	if err != nil {
		summary.Skipped = len(unique)
		summary.Stopped = true
		return summary, fmt.Errorf("read robots policy: %w", err)
	}
	if policy.Delay > f.config.Interval {
		f.config.Interval = policy.Delay
	}
	f.allowed = func(raw string) bool {
		return strings.HasPrefix(raw, gearvn.Origin) && policy.Allowed(strings.TrimPrefix(raw, gearvn.Origin))
	}
	encoder := json.NewEncoder(out)
	for _, raw := range unique {
		result := Result{URL: raw, AttemptedAt: time.Now().UTC()}
		body, finalURL, err := f.get(ctx, raw)
		if err != nil {
			result.Failure = classify(err)
		} else {
			result.Observation, err = gearvn.Parse(bytes.NewReader(body), finalURL, time.Now())
			if err != nil {
				result.Failure = failure("parse_failure", err.Error())
			}
		}
		if result.Failure != nil {
			summary.Failed++
		} else {
			summary.Succeeded++
		}
		if err := encoder.Encode(result); err != nil {
			return summary, fmt.Errorf("write result: %w", err)
		}
		if result.Failure != nil {
			switch result.Failure.Kind {
			case "access_denied", "throttled", "policy_denied", "budget_exhausted", "cancelled", "timeout":
				summary.Stopped = true
			}
			if summary.Stopped {
				break
			}
		}
	}
	summary.Skipped = summary.Unique - summary.Succeeded - summary.Failed
	if summary.Failed > 0 || summary.Skipped > 0 {
		return summary, fmt.Errorf("run incomplete: %d failed, %d skipped", summary.Failed, summary.Skipped)
	}
	return summary, nil
}
