package gearvn

import (
	"bufio"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var agentToken = regexp.MustCompile(`^(?:[A-Za-z_-]+|\*)$`)

type rule struct {
	pattern *regexp.Regexp
	length  int
	allow   bool
}
type Policy struct {
	rules []rule
	Delay time.Duration
}

// ParsePolicy supports the robots rules used by GearVN and standard wildcard
// path matching. Matching groups are combined; the longest user-agent wins.
// Malformed policy rules fail closed rather than granting permission.
func ParsePolicy(body string) (Policy, error) {
	if !utf8.ValidString(body) {
		return Policy{}, fmt.Errorf("robots policy is not UTF-8")
	}
	type group struct {
		agents []string
		rules  []rule
		delay  time.Duration
	}
	var groups []group
	current := group{}
	started := false
	hadRules := false
	// RFC 9309 permits CR, LF, and CRLF as line terminators.
	body = strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\r", "\n")
	scanner := bufio.NewScanner(strings.NewReader(body))
	scanner.Buffer(make([]byte, 4096), 1<<20)
	for scanner.Scan() {
		line, _, _ := strings.Cut(scanner.Text(), "#")
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			if strings.TrimSpace(line) != "" {
				return Policy{}, fmt.Errorf("malformed robots policy line")
			}
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		if key == "user-agent" {
			if !agentToken.MatchString(value) {
				return Policy{}, fmt.Errorf("invalid robots user-agent token")
			}
			if hadRules {
				groups = append(groups, current)
				current = group{}
				hadRules = false
			}
			current.agents = append(current.agents, strings.ToLower(value))
			started = true
			continue
		}
		if len(current.agents) == 0 {
			continue
		}
		switch key {
		case "allow", "disallow":
			hadRules = true
			if value == "" {
				continue
			}
			if !strings.HasPrefix(value, "/") {
				return Policy{}, fmt.Errorf("invalid robots path rule")
			}
			for _, c := range value {
				if c <= ' ' || c == 0x7f {
					return Policy{}, fmt.Errorf("invalid whitespace or control character in robots path")
				}
			}
			end := strings.HasSuffix(value, "$")
			value = strings.TrimSuffix(value, "$")
			parts := strings.Split(value, "*")
			for i := range parts {
				parts[i] = regexp.QuoteMeta(parts[i])
			}
			pattern := "^" + strings.Join(parts, ".*")
			if end {
				pattern += "$"
			}
			r, err := regexp.Compile(pattern)
			if err != nil {
				return Policy{}, fmt.Errorf("invalid robots rule")
			}
			current.rules = append(current.rules, rule{r, len(strings.ReplaceAll(value, "*", "")), key == "allow"})
		case "crawl-delay":
			hadRules = true
			seconds, err := strconv.ParseFloat(value, 64)
			if err != nil || !(seconds >= 0 && seconds <= 86400) {
				return Policy{}, fmt.Errorf("unsupported crawl delay")
			}
			current.delay = time.Duration(seconds * float64(time.Second))
		}
	}
	if err := scanner.Err(); err != nil {
		return Policy{}, fmt.Errorf("read robots policy: %w", err)
	}
	if !started {
		return Policy{}, fmt.Errorf("robots policy contains no user-agent groups")
	}
	groups = append(groups, current)
	best := -1
	var policy Policy
	for _, g := range groups {
		score := -1
		for _, a := range g.agents {
			if a == "*" {
				if score < 0 {
					score = 0
				}
			} else if a != "" && strings.Contains("deltaprice", a) && len(a) > score {
				score = len(a)
			}
		}
		if score < 0 || score < best {
			continue
		}
		if score > best {
			policy = Policy{}
			best = score
		}
		policy.rules = append(policy.rules, g.rules...)
		if g.delay > policy.Delay {
			policy.Delay = g.delay
		}
	}
	return policy, nil
}

func (p Policy) Allowed(path string) bool {
	best := -1
	allow := true
	for _, r := range p.rules {
		if r.pattern.MatchString(path) && (r.length > best || (r.length == best && r.allow)) {
			best = r.length
			allow = r.allow
		}
	}
	return allow
}
