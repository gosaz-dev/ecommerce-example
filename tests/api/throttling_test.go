package api_test

import (
	"net/http"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
)

func TestReviewsThrottle_AnonRateExceededReturns429(t *testing.T) {
	// covers: F-api-025, F-api-057, F-api-058, F-api-059, F-api-063
	app := harness.New(t)

	// Anon rate is 2/min on reviews viewset. First two allowed, third throttled.
	for i := 0; i < 2; i++ {
		resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/reviews/", "", nil, nil)
		requireStatus(t, resp, body, http.StatusOK)
	}
	resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/reviews/", "", nil, nil)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("3rd anon request status = %d, want 429 (body=%s)", resp.StatusCode, body)
	}
	if ra := resp.Header.Get("Retry-After"); ra == "" {
		t.Fatalf("expected Retry-After header on 429, got none (headers=%v)", resp.Header)
	}
}

func TestReviewsThrottle_DifferentUserNotThrottled(t *testing.T) {
	// covers: F-api-025, F-api-057, F-api-058
	app := harness.New(t)
	alice := app.Login(t, harness.AliceEmail, harness.AlicePassword)
	bob := app.Login(t, harness.BobEmail, harness.BobPassword)

	resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/reviews/", alice, nil, nil)
	requireStatus(t, resp, body, http.StatusOK)

	// Different authenticated user has a separate user-throttle bucket.
	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/reviews/", bob, nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
}
