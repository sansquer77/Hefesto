package server

import (
	"encoding/json"
	"testing"

	"github.com/Autumn-27/hefesto/notify"
)

func TestNotificationAPIIsEmailOnly(t *testing.T) {
	_, _, request := trafficEvidenceServer(t)

	meta := request("GET", "/api/notify/meta", "")
	if meta.Code != 200 {
		t.Fatalf("notify meta: HTTP %d: %s", meta.Code, meta.Body.String())
	}
	var body struct {
		Kinds []struct {
			Kind string `json:"kind"`
		} `json:"kinds"`
	}
	if err := json.Unmarshal(meta.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Kinds) != 1 || body.Kinds[0].Kind != notify.KindEmail {
		t.Fatalf("notification kinds = %#v, want only email", body.Kinds)
	}

	removed := request("POST", "/api/notify/channels", `{"name":"legacy","kind":"telegram","config":{}}`)
	if removed.Code != 400 {
		t.Fatalf("removed channel kind was accepted: HTTP %d: %s", removed.Code, removed.Body.String())
	}
}
