package main

import (
	"context"
	"github.com/benoitpetit/xsh/core"
	"testing"
)

func TestWriteConfirmation(t *testing.T) {
	for op, body := range map[string]map[string]any{
		"like":     {"data": map[string]any{"favorite_tweet": "Done"}},
		"unlike":   {"data": map[string]any{"unfavorite_tweet": "Done"}},
		"follow":   {"id_str": "12", "following": true},
		"unfollow": {"id_str": "12", "following": false},
	} {
		r := request{Op: op, Value: "12"}
		if confirm(r, body).Data != true || confirm(r, nil).Error != "result_unknown" {
			t.Fatal(op)
		}
		body["errors"] = []any{map[string]any{"code": float64(88)}}
		if confirm(r, body).Error != "rate_limited" {
			t.Fatal(op)
		}
	}
}
func TestFailure(t *testing.T) {
	for err, code := range map[error]string{
		&core.APIError{StatusCode: 403}: "permission_denied", &core.AuthError{}: "authentication_required",
		&core.RateLimitError{}: "rate_limited", context.DeadlineExceeded: "result_unknown",
	} {
		if failure(err, true).Error != code {
			t.Fatal(code)
		}
	}
	if run(context.Background(), []byte(`{"op":"like"}`)) != `{"error":"authentication_required"}` {
		t.Fatal("expected auth failure")
	}
}
