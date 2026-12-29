package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/notify"
)

func TestNotifyAPIExposesOnlyEmail(t *testing.T) {
	_, _, request := trafficEvidenceServer(t)

	meta := request("GET", "/api/notify/meta", "")
	if meta.Code != 200 {
		t.Fatalf("GET meta: %d %s", meta.Code, meta.Body)
	}
	var response struct {
		Kinds []struct {
			Kind string `json:"kind"`
		} `json:"kinds"`
	}
	if err := json.Unmarshal(meta.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Kinds) != 1 || response.Kinds[0].Kind != notify.KindEmail {
		t.Fatalf("notification kinds = %+v, want only email", response.Kinds)
	}

	for _, kind := range []string{"telegram", "webhook", "dingtalk", "feishu", "wecom", "discord"} {
		body, _ := json.Marshal(map[string]any{
			"name": kind, "kind": kind, "config": map[string]any{},
		})
		r := request("POST", "/api/notify/channels", string(body))
		if r.Code != 400 {
			t.Errorf("creating %q returned %d, want 400: %s", kind, r.Code, r.Body)
		}
	}
}

func TestNotifyEmailChannelMasksAndPreservesPassword(t *testing.T) {
	s, _, request := trafficEvidenceServer(t)
	cfg := map[string]any{
		"host": "smtp.example.com", "port": 587,
		"username": "mailer", "password": "do-not-echo",
		"from": "artex@example.com", "to": []string{"ops@example.com"}, "tls": false,
	}
	body, _ := json.Marshal(map[string]any{
		"name": "email test", "kind": notify.KindEmail, "config": cfg,
	})
	created := request("POST", "/api/notify/channels", string(body))
	if created.Code != 200 {
		t.Fatalf("create email channel: %d %s", created.Code, created.Body)
	}
	var result struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil || result.ID == 0 {
		t.Fatalf("invalid create response: %s (%v)", created.Body, err)
	}
	t.Cleanup(func() { s.m.pg.Exec(`DELETE FROM notification_channels WHERE id=$1`, result.ID) })

	listed := request("GET", "/api/notify/channels", "")
	if listed.Code != 200 {
		t.Fatalf("list channels: %d %s", listed.Code, listed.Body)
	}
	if strings.Contains(listed.Body.String(), "do-not-echo") {
		t.Fatal("SMTP password was returned by the channels API")
	}

	patch, _ := json.Marshal(map[string]any{
		"name":   "renamed email",
		"config": map[string]any{"password": notify.MaskedValue("do-not-echo")},
	})
	updated := request("PATCH", fmt.Sprintf("/api/notify/channels/%d", result.ID), string(patch))
	if updated.Code != 200 {
		t.Fatalf("PATCH email channel: %d %s", updated.Code, updated.Body)
	}
	ch, err := s.m.pg.NotificationChannelByID(t.Context(), result.ID)
	if err != nil {
		t.Fatal(err)
	}
	var stored map[string]any
	if err := json.Unmarshal(ch.Config, &stored); err != nil {
		t.Fatal(err)
	}
	if stored["password"] != "do-not-echo" || ch.Name != "renamed email" {
		t.Fatalf("masked update did not preserve the password/name: config=%v name=%q", stored, ch.Name)
	}

	changeHost, _ := json.Marshal(map[string]any{
		"config": map[string]any{
			"host": "smtp.other.example", "password": notify.MaskedValue("do-not-echo"),
		},
	})
	rejected := request("PATCH", fmt.Sprintf("/api/notify/channels/%d", result.ID), string(changeHost))
	if rejected.Code != 400 || !strings.Contains(rejected.Body.String(), "password") {
		t.Fatalf("changing SMTP host with a masked old password should fail, got %d %s", rejected.Code, rejected.Body)
	}
}

func TestUnsupportedLegacyChannelCannotBeEditedOrTested(t *testing.T) {
	s, _, request := trafficEvidenceServer(t)
	var id int64
	err := s.m.pg.QueryRowContext(t.Context(), `INSERT INTO notification_channels
(name,kind,enabled,config,mode,filter,rate_per_min)
VALUES($1,$2,true,$3,$4,'{}',20) RETURNING id`,
		"legacy telegram", "telegram", `{"bot_token":"legacy-secret","chat_id":"123"}`, db.NotifyModeRealtime).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.m.pg.Exec(`DELETE FROM notification_channels WHERE id=$1`, id) })

	listed := request("GET", "/api/notify/channels", "")
	if listed.Code != 200 || strings.Contains(listed.Body.String(), "legacy-secret") {
		t.Fatalf("legacy config should be hidden: %d %s", listed.Code, listed.Body)
	}
	if r := request("PATCH", fmt.Sprintf("/api/notify/channels/%d", id), `{}`); r.Code != 400 {
		t.Fatalf("editing unsupported legacy channel returned %d, want 400: %s", r.Code, r.Body)
	}
	if r := request("POST", fmt.Sprintf("/api/notify/channels/%d/test", id), `{}`); r.Code != 400 {
		t.Fatalf("testing unsupported legacy channel returned %d, want 400: %s", r.Code, r.Body)
	}
}

func TestNotifyLimitValue(t *testing.T) {
	for _, tc := range []struct {
		value string
		ok    bool
		want  int
	}{
		{"", false, 120},
		{"0", true, 0},
		{"4000", true, 4000},
		{"4001", true, 120},
		{"bad", true, 120},
	} {
		if got := notifyLimitValue(tc.value, tc.ok, 120, 4000); got != tc.want {
			t.Errorf("notifyLimitValue(%q, %v) = %d, want %d", tc.value, tc.ok, got, tc.want)
		}
	}
}
