package gearvn

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

const Origin = "https://gearvn.com"

var productPath = regexp.MustCompile(`^/products/[a-z0-9]+(?:-[a-z0-9]+)*$`)

// ValidateURL deliberately rejects all query parameters until variant URL
// semantics have been verified. It never silently drops variant identity.
func ValidateURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "gearvn.com" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" ||
		!productPath.MatchString(u.Path) || strings.Contains(raw, "#") {
		return "", fmt.Errorf("unsupported GearVN product URL")
	}
	return u.String(), nil
}
