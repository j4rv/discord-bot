//go:build cgo

package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/bwmarrin/discordgo"
	"github.com/jmoiron/sqlx"
)

type linkTransport func(*http.Request) (*http.Response, error)

func (f linkTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestTwitterReplies(t *testing.T) {
	const tweet = "https://x.com/user/status/1?s=20"
	const fixed = "https://fxtwitter.com/user/status/1"
	for _, tc := range []struct {
		name, content, reply, methods string
		failMethod                    string
		disabled, suppressed, isReply bool
	}{
		{name: "single", content: tweet, reply: fixed, methods: "POST PATCH"},
		{name: "multiple", content: "@everyone " + tweet + " https://www.twitter.com/u/status/2?t=abc",
			reply: fixed + "\nhttps://fxtwitter.com/u/status/2", methods: "POST PATCH", isReply: true},
		{name: "mixed", content: tweet + " https://example.org/page", reply: fixed, methods: "POST"},
		{name: "failed reply", content: tweet, reply: fixed, methods: "POST", failMethod: http.MethodPost},
		{name: "failed suppression", content: tweet, reply: fixed, methods: "POST PATCH", failMethod: http.MethodPatch},
		{name: "hidden", content: "<" + tweet + ">"},
		{name: "spoiler", content: "||look " + tweet + "||"},
		{name: "code", content: "`" + tweet + "`"},
		{name: "suppressed", content: tweet, suppressed: true},
		{name: "disabled", content: tweet, disabled: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := sqlx.MustOpen("sqlite3", ":memory:")
			defer db.Close()
			createTableServerProperties(db)
			createTableScheduledActions(db)
			oldServer, oldScheduler := serverDS, schedulerDS
			defer func() { serverDS, schedulerDS = oldServer, oldScheduler }()
			serverDS, schedulerDS = serverDataStore{db}, scheduledActionsDataStore{db}
			if !tc.disabled {
				if err := serverDS.setServerProperty("guild", serverPropFixBadEmbedLinks, serverPropYes); err != nil {
					t.Fatal(err)
				}
			}

			ds, err := discordgo.New("")
			if err != nil {
				t.Fatal(err)
			}
			mc := &discordgo.MessageCreate{Message: &discordgo.Message{
				ID: "original", ChannelID: "channel", GuildID: "guild", Content: tc.content,
				Author: &discordgo.User{ID: "author"},
			}}
			if tc.isReply {
				mc.ReferencedMessage = &discordgo.Message{ID: "parent"}
			}
			if tc.suppressed {
				mc.Flags = discordgo.MessageFlagsSuppressEmbeds
			}
			var methods []string
			ds.Client.Transport = linkTransport(func(r *http.Request) (*http.Response, error) {
				methods = append(methods, r.Method)
				status := http.StatusOK
				switch r.Method {
				case http.MethodPost:
					var reply discordgo.MessageSend
					if err := json.NewDecoder(r.Body).Decode(&reply); err != nil {
						t.Fatal(err)
					}
					if !strings.HasSuffix(r.URL.Path, "/channels/channel/messages") || reply.Reference == nil || reply.Reference.MessageID != mc.ID || reply.Content != tc.reply {
						t.Errorf("unexpected reply to %v: %q", reply.Reference, reply.Content)
					}
					if m := reply.AllowedMentions; m == nil || m.RepliedUser || len(m.Parse) != 0 {
						t.Errorf("unexpected mentions: %+v", m)
					}
				case http.MethodPatch:
					var edit discordgo.MessageEdit
					if err := json.NewDecoder(r.Body).Decode(&edit); err != nil {
						t.Fatal(err)
					}
					if !strings.HasSuffix(r.URL.Path, "/channels/channel/messages/original") || edit.Flags != discordgo.MessageFlagsSuppressEmbeds || edit.Content != nil {
						t.Errorf("unexpected edit to %s: %+v", r.URL, edit)
					}
				}
				if r.Method == tc.failMethod {
					status = http.StatusForbidden
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"id":"fixed"}`))}, nil
			})
			processMessageWithBadEmbedLinks(ds, mc, context.Background())
			if got := strings.Join(methods, " "); got != tc.methods {
				t.Errorf("requests: got %q, want %q", got, tc.methods)
			}
			if tc.reply != "" && tc.failMethod != http.MethodPost {
				actions, err := schedulerDS.getScheduledActionsByTargetIDAndActionType("fixed", actionTypeFixedMessageAuthor)
				if err != nil || len(actions) != 1 || actions[0].ActionData != mc.Author.ID {
					t.Errorf("missing author: %+v, %v", actions, err)
				}
			}
		})
	}
}
