// channels_platforms.go - the three platform adapters of the chat channel bridge (channels.go): Telegram (long
// polling), Slack (Events API) and Discord (interactions endpoint).
//
// Inputs / trust boundaries: Telegram's getUpdates answers (over TLS to api.telegram.org, still size-capped and
// shape-checked), Slack and Discord webhook requests (anyone can send one; only a valid platform signature makes it
// count). Outputs: one reply per message through each platform's HTTPS API.
//
// Security controls:
//   - Slack: X-Slack-Signature = v0=HMAC-SHA256(signing secret, "v0:" + timestamp + ":" + raw body), compared in
//     constant time, timestamp within 5 minutes, event ids deduplicated (Slack retries) in a bounded list
//     (CWE-345, CWE-294, CWE-208, ADR-053).
//   - Discord: Ed25519 signature over timestamp + raw body with the application's public key, timestamp within
//     5 minutes; link codes are sent as ephemeral replies (only the asker sees them) (CWE-347, CWE-200).
//   - Telegram: private chats only (a code or answer never lands in a group), bot messages ignored. The bot token is
//     in the request path, so request errors are never logged (CWE-532).
//   - Bodies capped at 64 KiB, answers capped per platform; tokens never logged or returned (CWE-400, CWE-522).
//
// Dependencies: Go standard library only.
package gateway

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	telegramAPI = "https://api.telegram.org"
	slackAPI    = "https://slack.com/api"
	discordAPI  = "https://discord.com/api/v10"

	telegramMaxReply = 4000
	slackMaxReply    = 3900
	discordMaxReply  = 1900
	channelSkew      = 300 // seconds a signed webhook timestamp may differ from now
	slackMaxSeen     = 2048
)

var (
	telegramTokenRe   = regexp.MustCompile(`^[0-9]{3,15}:[A-Za-z0-9_-]{30,64}$`)
	slackTokenRe      = regexp.MustCompile(`^xoxb-[A-Za-z0-9-]{10,250}$`)
	slackChannelIDRe  = regexp.MustCompile(`^[A-Z0-9]{6,32}$`)
	discordTokenRe    = regexp.MustCompile(`^[A-Za-z0-9._-]{20,512}$`)
	channelSecretFile = func(path, label string) (string, error) { return readSecretFile(path, label) }
)

// readOwnerOnly checks that path is a regular, owner-only file (the links file may exceed readSecretFile's 4 KiB cap).
func readOwnerOnly(path, label string) error {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() {
		return errors.New(label + " must be a regular file")
	}
	if runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0 {
		return errors.New(label + " must not be readable by group or others (chmod 600)") // CWE-732
	}
	return nil
}

// postJSON sends body to u with an optional bearer token; the answer is drained and capped. It returns the status.
func (b *channelBridge) postJSON(ctx context.Context, method, u, bearer string, body any) (int, []byte) {
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(raw))
	if err != nil {
		return 0, nil
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return 0, nil // SECURITY: never log err: its text holds the URL, which can hold a token (CWE-532)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(io.LimitReader(resp.Body, channelMaxBody))
	return resp.StatusCode, out
}

// ---- Telegram (long polling: no inbound port)

type telegramChannel struct {
	b     *channelBridge
	token string // SECURITY: never logged (CWE-532)
	base  string
}

func newTelegramChannel(b *channelBridge, file string) (*telegramChannel, error) {
	tok, err := channelSecretFile(file, "GATEWAY_CHANNELS_TELEGRAM_TOKEN_FILE")
	if err != nil {
		return nil, err
	}
	if !telegramTokenRe.MatchString(tok) {
		return nil, errors.New("GATEWAY_CHANNELS_TELEGRAM_TOKEN_FILE does not hold a Telegram bot token")
	}
	return &telegramChannel{b: b, token: tok, base: telegramAPI}, nil
}

type telegramUpdate struct {
	UpdateID int64 `json:"update_id"`
	Message  *struct {
		Text string `json:"text"`
		From *struct {
			ID    int64 `json:"id"`
			IsBot bool  `json:"is_bot"`
		} `json:"from"`
		Chat struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		} `json:"chat"`
	} `json:"message"`
}

// loop polls getUpdates until the bridge stops; errors back off from 2 s to 60 s.
func (t *telegramChannel) loop() {
	defer t.b.wg.Done()
	var offset int64
	wait := 2 * time.Second
	for t.b.ctx.Err() == nil {
		ups, err := t.poll(offset)
		if err != nil {
			log.Printf("channels: telegram poll failed (%v); retrying in %s", err, wait)
			select {
			case <-t.b.ctx.Done():
				return
			case <-time.After(wait):
			}
			wait = min(wait*2, 60*time.Second)
			continue
		}
		wait = 2 * time.Second
		for _, u := range ups {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			m := u.Message
			// SECURITY: private chats only, people only (no bots), text only.
			if m == nil || m.From == nil || m.From.IsBot || m.Chat.Type != "private" || m.Text == "" {
				continue
			}
			user, chat, text := strconv.FormatInt(m.From.ID, 10), m.Chat.ID, m.Text
			t.b.wg.Add(1)
			go func() {
				defer t.b.wg.Done()
				if reply := t.b.handle(t.b.ctx, channelTelegram, user, text); reply != "" {
					t.send(chat, reply)
				}
			}()
		}
	}
}

// poll asks for new messages (25 s long poll). The error text is fixed (no URL, so no token).
func (t *telegramChannel) poll(offset int64) ([]telegramUpdate, error) {
	q := url.Values{"timeout": {"25"}, "offset": {strconv.FormatInt(offset, 10)}, "allowed_updates": {`["message"]`}}
	req, err := http.NewRequestWithContext(t.b.ctx, http.MethodGet, t.base+"/bot"+t.token+"/getUpdates?"+q.Encode(), nil)
	if err != nil {
		return nil, errors.New("bad request")
	}
	resp, err := t.b.client.Do(req)
	if err != nil {
		return nil, errors.New("telegram did not answer") // SECURITY: err holds the token URL (CWE-532)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20+1))
	if err != nil || len(raw) > 4<<20 {
		return nil, errors.New("answer too large")
	}
	var out struct {
		OK     bool             `json:"ok"`
		Result []telegramUpdate `json:"result"`
	}
	if resp.StatusCode != 200 || json.Unmarshal(raw, &out) != nil || !out.OK {
		return nil, errors.New("telegram refused (status " + strconv.Itoa(resp.StatusCode) + ")")
	}
	if len(out.Result) > 100 {
		out.Result = out.Result[:100]
	}
	return out.Result, nil
}

func (t *telegramChannel) send(chat int64, text string) {
	st, _ := t.b.postJSON(t.b.ctx, http.MethodPost, t.base+"/bot"+t.token+"/sendMessage", "",
		Map{"chat_id": chat, "text": capReply(text, telegramMaxReply)})
	if st != 200 {
		log.Printf("channels: telegram reply not delivered (status %d)", st)
	}
}

// ---- Slack (Events API)

type slackChannel struct {
	b      *channelBridge
	token  string // bot token; SECURITY: never logged
	secret []byte // signing secret
	base   string
	seen   map[string]float64 // event id -> first seen (unix); bounded, evicts oldest (ADR-053)
}

func newSlackChannel(b *channelBridge, tokenFile, secretFile string) (*slackChannel, error) {
	tok, err := channelSecretFile(tokenFile, "GATEWAY_CHANNELS_SLACK_TOKEN_FILE")
	if err != nil {
		return nil, err
	}
	if !slackTokenRe.MatchString(tok) {
		return nil, errors.New("GATEWAY_CHANNELS_SLACK_TOKEN_FILE does not hold a Slack bot token (xoxb-...)")
	}
	sec, err := channelSecretFile(secretFile, "GATEWAY_CHANNELS_SLACK_SIGNING_SECRET_FILE")
	if err != nil {
		return nil, err
	}
	if len(sec) < 16 || len(sec) > 128 {
		return nil, errors.New("GATEWAY_CHANNELS_SLACK_SIGNING_SECRET_FILE does not hold a Slack signing secret")
	}
	return &slackChannel{b: b, token: tok, secret: []byte(sec), base: slackAPI, seen: map[string]float64{}}, nil
}

// readSigned reads a webhook body (capped) and checks the timestamp window; it returns the body and timestamp.
func readSigned(w http.ResponseWriter, r *http.Request, tsHeader string, now time.Time) ([]byte, string, *apiErr) {
	if r.Method != http.MethodPost {
		return nil, "", newErr(405, "method not allowed", "method_not_allowed")
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, channelMaxBody))
	if err != nil {
		return nil, "", newErr(413, "body too large", "too_large")
	}
	ts := r.Header.Get(tsHeader)
	n, err := strconv.ParseInt(ts, 10, 64)
	// SECURITY: a stale or future timestamp is a replay (CWE-294).
	if err != nil || n < now.Unix()-channelSkew || n > now.Unix()+channelSkew {
		return nil, "", newErr(401, "invalid request signature", "unauthenticated")
	}
	return raw, ts, nil
}

// events serves POST /v1/channels/slack/events.
func (s *slackChannel) events(w http.ResponseWriter, r *http.Request) *apiErr {
	raw, ts, e := readSigned(w, r, "X-Slack-Request-Timestamp", s.b.now())
	if e != nil {
		return e
	}
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte("v0:" + ts + ":"))
	mac.Write(raw)
	want := "v0=" + hex.EncodeToString(mac.Sum(nil))
	// SECURITY: constant-time compare before any field is read (CWE-208, CWE-345).
	if !hmac.Equal([]byte(want), []byte(r.Header.Get("X-Slack-Signature"))) {
		return newErr(401, "invalid request signature", "unauthenticated")
	}
	var in struct {
		Type      string `json:"type"`
		Challenge string `json:"challenge"`
		EventID   string `json:"event_id"`
		Event     struct {
			Type        string `json:"type"`
			ChannelType string `json:"channel_type"`
			User        string `json:"user"`
			Text        string `json:"text"`
			Channel     string `json:"channel"`
			BotID       string `json:"bot_id"`
			Subtype     string `json:"subtype"`
		} `json:"event"`
	}
	if json.Unmarshal(raw, &in) != nil {
		return newErr(400, "bad body", "bad_request")
	}
	if in.Type == "url_verification" {
		if len(in.Challenge) > 256 {
			return newErr(400, "bad challenge", "bad_request")
		}
		return ok(w, Map{"challenge": in.Challenge})
	}
	ev := in.Event
	// Direct messages from people only; edits, joins and the bot's own messages carry a subtype or bot_id.
	if in.Type != "event_callback" || ev.Type != "message" || ev.ChannelType != "im" || ev.BotID != "" || ev.Subtype != "" ||
		!slackChannelIDRe.MatchString(ev.Channel) || len(in.EventID) > 64 {
		return ok(w, Map{"ok": true})
	}
	now := float64(s.b.now().Unix())
	s.b.mu.Lock()
	_, dup := s.seen[in.EventID]
	if !dup {
		if len(s.seen) >= slackMaxSeen {
			evictOldest(s.seen, func(v float64) float64 { return v })
		}
		s.seen[in.EventID] = now
	}
	s.b.mu.Unlock()
	if dup {
		return ok(w, Map{"ok": true}) // a retry of an event already handled
	}
	user, channel, text := ev.User, ev.Channel, ev.Text
	s.b.wg.Add(1)
	go func() { // answer after the 3 s Slack wants the acknowledgement in
		defer s.b.wg.Done()
		if reply := s.b.handle(s.b.ctx, channelSlack, user, text); reply != "" {
			st, body := s.b.postJSON(s.b.ctx, http.MethodPost, s.base+"/chat.postMessage", s.token, Map{"channel": channel, "text": capReply(reply, slackMaxReply)})
			if st != 200 || !bytes.Contains(body, []byte(`"ok":true`)) {
				log.Printf("channels: slack reply not delivered (status %d)", st)
			}
		}
	}()
	return ok(w, Map{"ok": true})
}

// ---- Discord (interactions endpoint: slash commands /ask, /link, /unlink)

type discordChannel struct {
	b     *channelBridge
	appID string
	pub   ed25519.PublicKey
	base  string
}

func parseDiscordKey(h string) (ed25519.PublicKey, error) {
	raw, err := hex.DecodeString(h)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, errors.New("GATEWAY_CHANNELS_DISCORD_PUBLIC_KEY must be the application's public key (64 hex)")
	}
	return ed25519.PublicKey(raw), nil
}

func newDiscordChannel(b *channelBridge, appID, pubHex string) (*discordChannel, error) {
	pub, err := parseDiscordKey(pubHex)
	if err != nil {
		return nil, err
	}
	return &discordChannel{b: b, appID: appID, pub: pub, base: discordAPI}, nil
}

// interactions serves POST /v1/channels/discord/interactions.
func (d *discordChannel) interactions(w http.ResponseWriter, r *http.Request) *apiErr {
	raw, ts, e := readSigned(w, r, "X-Signature-Timestamp", d.b.now())
	if e != nil {
		return e
	}
	sig, err := hex.DecodeString(r.Header.Get("X-Signature-Ed25519"))
	// SECURITY: Ed25519 over timestamp + raw body before any field is read (CWE-347).
	if err != nil || len(sig) != ed25519.SignatureSize || !ed25519.Verify(d.pub, append([]byte(ts), raw...), sig) {
		return newErr(401, "invalid request signature", "unauthenticated")
	}
	var in struct {
		Type   int    `json:"type"`
		Token  string `json:"token"`
		Member *struct {
			User struct {
				ID string `json:"id"`
			} `json:"user"`
		} `json:"member"`
		User *struct {
			ID string `json:"id"`
		} `json:"user"`
		Data struct {
			Name    string `json:"name"`
			Options []struct {
				Name  string `json:"name"`
				Value any    `json:"value"`
			} `json:"options"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &in) != nil {
		return newErr(400, "bad body", "bad_request")
	}
	if in.Type == 1 { // PING
		return ok(w, Map{"type": 1})
	}
	user := ""
	if in.Member != nil {
		user = in.Member.User.ID
	} else if in.User != nil {
		user = in.User.ID
	}
	if in.Type != 2 || !channelUserRe.MatchString(user) {
		return ok(w, Map{"type": 4, "data": Map{"content": "Unsupported.", "flags": 64}})
	}
	switch in.Data.Name {
	case "link", "unlink":
		// SECURITY: ephemeral (flags 64): only the asker sees a link code (CWE-200).
		reply := d.b.handle(r.Context(), channelDiscord, user, "/"+in.Data.Name)
		return ok(w, Map{"type": 4, "data": Map{"content": capReply(reply, discordMaxReply), "flags": 64}})
	case "ask":
	default:
		return ok(w, Map{"type": 4, "data": Map{"content": "Use /ask, /link or /unlink.", "flags": 64}})
	}
	text := ""
	for _, o := range in.Data.Options {
		if s, isStr := o.Value.(string); isStr && o.Name == "prompt" {
			text = s
		}
	}
	if !discordTokenRe.MatchString(in.Token) || strings.TrimSpace(text) == "" {
		return ok(w, Map{"type": 4, "data": Map{"content": "Write a question after /ask.", "flags": 64}})
	}
	tok := in.Token
	d.b.wg.Add(1)
	go func() { // deferred answer: Discord wants the first reply within 3 s
		defer d.b.wg.Done()
		reply := d.b.handle(d.b.ctx, channelDiscord, user, "/ask "+text)
		if reply == "" {
			reply = "No answer."
		}
		// SECURITY: the interaction token is in the path; errors are not logged with it (CWE-532).
		st, _ := d.b.postJSON(d.b.ctx, http.MethodPatch, d.base+"/webhooks/"+d.appID+"/"+tok+"/messages/@original", "",
			Map{"content": capReply(reply, discordMaxReply), "allowed_mentions": Map{"parse": []any{}}})
		if st != 200 {
			log.Printf("channels: discord reply not delivered (status %d)", st)
		}
	}()
	// Ephemeral too: an answer may hold the person's own context, so it is shown to them only.
	return ok(w, Map{"type": 5, "data": Map{"flags": 64}})
}
