// Package main is the small c-archive entrypoint embedded by venire_social_core.
// It intentionally does not import cmd, display or browser.
package main

/*
#include <stdlib.h>
#include <stdint.h>
*/
import "C"

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"
	"unsafe"

	"github.com/benoitpetit/xsh/core"
	"github.com/benoitpetit/xsh/models"
)

func main() {}

type request struct {
	Op          string
	Value       string
	Cursor      string
	Limit       int
	Credentials core.AuthCredentials
}
type reply struct {
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
}

type operation struct {
	ctx    context.Context
	cancel context.CancelFunc
}

var pending sync.Map

//export VenireXBegin
func VenireXBegin(id C.uint64_t) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	pending.Store(id, operation{ctx, cancel})
}

//export VenireXCancel
func VenireXCancel(id C.uint64_t) {
	if v, ok := pending.LoadAndDelete(id); ok {
		v.(operation).cancel()
	}
}

//export VenireXFree
func VenireXFree(p *C.char) { C.free(unsafe.Pointer(p)) }

//export VenireXCall
func VenireXCall(id C.uint64_t, p *C.char, size C.int) (out *C.char) {
	defer func() {
		if recover() != nil {
			out = C.CString(`{"error":"internal"}`)
		}
	}()
	if p == nil || size <= 0 || size > 64<<10 {
		return C.CString(`{"error":"invalid_argument"}`)
	}
	v, ok := pending.Load(id)
	if !ok {
		return C.CString(`{"error":"cancelled"}`)
	}
	ctx := v.(operation).ctx
	return C.CString(run(ctx, C.GoBytes(unsafe.Pointer(p), size)))
}

func run(ctx context.Context, raw []byte) string {
	var req request
	if json.Unmarshal(raw, &req) != nil {
		return `{"error":"invalid_argument"}`
	}
	res := dispatch(ctx, req)
	buf, err := json.Marshal(res)
	if err != nil || len(buf) > 8<<20 {
		return `{"error":"internal"}`
	}
	return string(buf)
}

func failure(err error, write bool) reply {
	var rate *core.RateLimitError
	var auth *core.AuthError
	var api *core.APIError
	switch {
	case errors.As(err, &auth):
		return reply{Error: "authentication_required"}
	case errors.As(err, &rate):
		return reply{Error: "rate_limited"}
	case errors.As(err, &api):
		switch api.StatusCode {
		case 401:
			return reply{Error: "authentication_required"}
		case 403:
			return reply{Error: "permission_denied"}
		case 429:
			return reply{Error: "rate_limited"}
		case 404:
			return reply{Error: "unavailable"}
		}
	}
	if write {
		return reply{Error: "result_unknown"}
	}
	if errors.Is(err, context.Canceled) {
		return reply{Error: "cancelled"}
	}
	return reply{Error: "request_failed"}
}

func dispatch(ctx context.Context, r request) reply {
	if !r.Credentials.IsValid() {
		return reply{Error: "authentication_required"}
	}
	c, err := core.NewXClientWithRequestConfig(&r.Credentials, "", "", core.RequestConfig{
		Timeout: 25, MaxRetries: 1, MaxResponseBytes: 8 << 20, Delay: core.DefaultDelaySec,
	})
	if err != nil {
		return reply{Error: "unavailable"}
	}
	defer c.Close()
	c.SetContext(ctx)
	switch r.Op {
	case "account":
		u, err := core.GetViewer(c)
		if err != nil || u == nil {
			return failure(err, false)
		}
		return reply{Data: u}
	case "searchUsers":
		users, next, err := core.SearchUsers(c, r.Value, r.Limit, r.Cursor)
		if err != nil {
			return failure(err, false)
		}
		if users == nil {
			users = []*models.User{}
		}
		return reply{Data: map[string]any{"users": users, "cursor_bottom": next}}
	case "searchPosts", "userTimeline":
		var page *models.TimelineResponse
		if r.Op == "searchPosts" {
			page, err = core.SearchTweets(c, r.Value, "Latest", r.Limit, r.Cursor)
		} else {
			page, err = core.GetUserTweets(c, r.Value, r.Limit, r.Cursor, false)
		}
		if err != nil || page == nil {
			return failure(err, false)
		}
		return reply{Data: page}
	}
	var result map[string]any
	switch r.Op {
	case "like":
		result, err = core.LikeTweet(c, r.Value)
	case "unlike":
		result, err = core.UnlikeTweet(c, r.Value)
	case "follow":
		result, err = core.FollowUser(c, r.Value)
	case "unfollow":
		result, err = core.UnfollowUser(c, r.Value)
	default:
		return reply{Error: "unsupported"}
	}
	if err != nil {
		return failure(err, true)
	}
	return confirm(r, result)
}

// HTTP 200 may contain GraphQL errors. Never infer a successful mutation from
// the status alone, and never forward upstream error bodies to the application.
func confirm(r request, res map[string]any) reply {
	if errs, ok := res["errors"].([]any); ok && len(errs) > 0 {
		item, _ := errs[0].(map[string]any)
		switch item["code"] {
		case float64(32), float64(89), float64(215):
			return reply{Error: "authentication_required"}
		case float64(88):
			return reply{Error: "rate_limited"}
		case float64(64), float64(220):
			return reply{Error: "permission_denied"}
		}
		return reply{Error: "result_unknown"}
	}
	if r.Op == "like" || r.Op == "unlike" {
		data, _ := res["data"].(map[string]any)
		field := "favorite_tweet"
		if r.Op == "unlike" {
			field = "unfavorite_tweet"
		}
		if data[field] == "Done" {
			return reply{Data: true}
		}
	} else if res["id_str"] == r.Value && res["following"] == (r.Op == "follow") {
		return reply{Data: true}
	}
	return reply{Error: "result_unknown"}
}
