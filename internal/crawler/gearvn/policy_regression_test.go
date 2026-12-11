package gearvn

import (
	"strings"
	"testing"
)

func TestRobotsLineEndings(t *testing.T) {
	for _, sep := range []string{"\r", "\n", "\r\n"} {
		t.Run(strings.ReplaceAll(strings.ReplaceAll(sep, "\r", "CR"), "\n", "LF"), func(t *testing.T) {
			p, err := ParsePolicy(strings.Join([]string{"User-agent: *", "Allow: /", "Disallow: /products/", "User-agent: OtherBot", "Allow: /"}, sep) + sep)
			if err != nil {
				t.Fatal(err)
			}
			if p.Allowed("/products/test-product") {
				t.Fatal("disallow group became allow-all")
			}
		})
	}
}

func TestMalformedRobotsAgentsCannotAllowAll(t *testing.T) {
	for _, agent := range []string{"DeltaPrice/0.1", "* OtherBot", "DeltaPrice OtherBot", "123", "*\x00"} {
		if _, err := ParsePolicy("User-agent: " + agent + "\nDisallow: /\n"); err == nil {
			t.Fatalf("malformed agent %q accepted", agent)
		}
	}
}

func TestMalformedRobotsPathsFailClosed(t *testing.T) {
	for _, path := range []string{"/products/\x00", "/products/\ttest", "/products/test product", "/products/\x7f", "/products/\xff"} {
		if _, err := ParsePolicy("User-agent: *\nDisallow: " + path + "\n"); err == nil {
			t.Fatalf("malformed path %q accepted", path)
		}
	}
}

func TestRobotsGroupingAndRulePrecedence(t *testing.T) {
	p, err := ParsePolicy("User-agent: *\rDisallow: /\rUser-agent: DELTAPRICE\nUser-agent: AnotherBot\nDisallow: /products/private\nAllow: /products/private-public$\r\nUser-agent: deltaprice\r\nDisallow: /products/other\r\n")
	if err != nil {
		t.Fatal(err)
	}
	if !p.Allowed("/products/public") || p.Allowed("/products/private") || !p.Allowed("/products/private-public") || p.Allowed("/products/private-public-more") || p.Allowed("/products/other") {
		t.Fatal("specific groups were not merged with longest path precedence")
	}
}
