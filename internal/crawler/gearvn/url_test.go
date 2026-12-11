package gearvn

import "testing"

func TestValidateURL(t *testing.T) {
	if got, err := ValidateURL(testURL); err != nil || got != testURL {
		t.Fatal(got, err)
	}
	for _, raw := range []string{"http://gearvn.com/products/test-product", "https://gearvn.com:443/products/test-product", "https://gearvn.com.evil.test/products/test-product", "https://www.gearvn.com/products/test-product", "https://gearvn.com@127.0.0.1/products/test-product", "https://gearvn.com/products/test-product?variant=1", testURL + "?", testURL + "#", testURL + "#variant", "https://gearvn.com/products/test%2dproduct", "https://gearvn.com/products/../api/test", "https://gearvn.com/api/products", "https://127.0.0.1/products/test-product", testURL + "/", "//gearvn.com/products/test-product", "https://gearvn.com/products/a%2fb"} {
		t.Run(raw, func(t *testing.T) {
			if _, err := ValidateURL(raw); err == nil {
				t.Fatal("accepted", raw)
			}
		})
	}
}
