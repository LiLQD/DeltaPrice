package main

import (
	"bytes"
	"context"
	"testing"
)

func TestCLIRequiresOptInAndValidLimits(t *testing.T) {
	for _, args := range [][]string{nil, {"https://gearvn.com/products/test"}, {"-live"}, {"-live", "-interval=1s", "https://gearvn.com/products/test"}, {"-bad-flag"}} {
		var out, err bytes.Buffer
		if code := run(context.Background(), args, &out, &err); code != 2 || out.Len() != 0 {
			t.Fatalf("%v: code=%d output=%s", args, code, out.String())
		}
	}
	var out, err bytes.Buffer
	if code := run(context.Background(), []string{"-help"}, &out, &err); code != 0 {
		t.Fatal(code)
	}
}
