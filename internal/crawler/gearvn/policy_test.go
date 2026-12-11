package gearvn

import (
	"testing"
	"time"
)

func TestPolicy(t *testing.T) {
	p, err := ParsePolicy("User-agent: *\nAllow: /\nDisallow: /api/\nUser-agent: GPTBot\nDisallow: /\nUser-Agent: *\nDisallow: /products/private*\nAllow: /products/private-public$\nCrawl-delay: 3\n")
	if err != nil {
		t.Fatal(err)
	}
	if p.Delay != 3*time.Second || !p.Allowed("/products/laptop") || p.Allowed("/api/products") || p.Allowed("/products/private-thing") || !p.Allowed("/products/private-public") || p.Allowed("/products/private-public-extra") {
		t.Fatalf("policy rules not respected: %+v", p)
	}
	p, err = ParsePolicy("User-agent: *\nAllow: /\nUser-agent: DeltaPrice\nDisallow: /\n")
	if err != nil || p.Allowed("/products/laptop") {
		t.Fatal("specific policy ignored", err)
	}
	for _, s := range []string{"<html>challenge</html>", "User-agent: *\nDisallow: invalid", "User-agent: *\nCrawl-delay: NaN", "User-agent:\nDisallow: /", "User-agent: *\nDisallow /"} {
		if _, err := ParsePolicy(s); err == nil {
			t.Fatalf("accepted invalid policy %q", s)
		}
	}
}
