package core

import (
	"encoding/json"
	"testing"
)

func TestVenirePeople(t *testing.T) {
	client := &XClient{requestWithOperationHook: func(method, _ string, _, body map[string]interface{}, _ int, _, op string) (map[string]interface{}, error) {
		v := body["variables"].(map[string]interface{})
		if op != "SearchTimeline" || method != "POST" || v["product"] != "People" || v["cursor"] != "start" || v["rawQuery"] != "test" {
			t.Fatal("wrong search request")
		}
		var m map[string]any
		err := json.Unmarshal([]byte(`{"data":{"search_by_raw_query":{"search_timeline":{"timeline":{"instructions":[{"type":"TimelineAddEntries","entries":[
    {"entryId":"user-22","content":{"itemContent":{"user_results":{"result":{"rest_id":"22","legacy":{"screen_name":"test"}}}}}},
    {"entryId":"cursor-bottom-0","content":{"cursorType":"Bottom","value":"next"}}
  ]}]}}}}}`), &m)
		return m, err
	}}
	users, next, err := SearchUsers(client, "test", 20, "start")
	if err != nil || len(users) != 1 || users[0].ID != "22" || next != "next" {
		t.Fatalf("users=%v next=%s err=%v", users, next, err)
	}
}
