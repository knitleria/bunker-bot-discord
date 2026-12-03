package discordbot

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gamemodel "bunker_bot_discord/internal/game"
)

type trackedBody struct {
	io.Reader
	closed bool
	read   int
}

func (b *trackedBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	b.read += n
	return n, err
}
func (b *trackedBody) Close() error { b.closed = true; return nil }

type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestAttachmentSizeLimitAndBodyClose(t *testing.T) {
	for _, size := range []int{0, attachmentLimit - 1, attachmentLimit, attachmentLimit + 1, attachmentLimit * 2} {
		t.Run(stringValue(size), func(t *testing.T) {
			payload := bytes.Repeat([]byte("a"), size)
			body := &trackedBody{Reader: bytes.NewReader(payload)}
			client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				response := fakeHTTPResponse(200, "")
				response.Body = body
				return response, nil
			})}
			data, err := downloadAttachmentWithClient("https://attachment.test/config", client)
			if size > attachmentLimit {
				if err == nil || data != nil || !strings.Contains(err.Error(), "exceeds") {
					t.Fatal("oversized attachment not explicitly rejected")
				}
			} else if err != nil || !bytes.Equal(data, payload) {
				t.Fatalf("valid attachment rejected or truncated: %v", err)
			}
			if !body.closed || body.read > attachmentLimit+1 {
				t.Fatalf("closed=%v, bytes read=%d", body.closed, body.read)
			}
		})
	}
}

func TestAttachmentHTTPAndReadErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		reader io.Reader
	}{
		{"HTTP error", 404, strings.NewReader("private content")},
		{"read error", 200, brokenReader{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := &trackedBody{Reader: tc.reader}
			client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				resp := fakeHTTPResponse(tc.status, "")
				resp.Body = body
				return resp, nil
			})}
			if data, err := downloadAttachmentWithClient("https://attachment.test/config", client); err == nil || data != nil {
				t.Fatal("download error not returned")
			}
			if !body.closed {
				t.Fatal("response body not closed")
			}
		})
	}
}

func TestAttachmentTimeout(t *testing.T) {
	client := &http.Client{Timeout: 20 * time.Millisecond, Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()
		return nil, req.Context().Err()
	})}
	if _, err := downloadAttachmentWithClient("https://attachment.test/config", client); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline error, got %v", err)
	}
}

func TestDownloadAttachmentSetsTimeoutWithoutChangingDefaultClient(t *testing.T) {
	old := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = old })
	called := false
	http.DefaultClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		called = true
		deadline, ok := req.Context().Deadline()
		if !ok || time.Until(deadline) > attachmentTimeout || time.Until(deadline) <= 0 {
			t.Fatal("download has no valid timeout")
		}
		return fakeHTTPResponse(200, "config"), nil
	})}
	if _, err := downloadAttachment("https://attachment.test/config"); err != nil {
		t.Fatal(err)
	}
	if !called || http.DefaultClient.Timeout != 0 {
		t.Fatal("default client was mutated")
	}
}

func TestInvalidAttachmentNeverReplacesExistingGame(t *testing.T) {
	config, err := os.ReadFile("../../testdata/config.example.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, payload := range []string{"{", `{"players":[null],"pools":{}}`, string(config) + strings.Repeat(" ", attachmentLimit)} {
		t.Run(stringValue(len(payload)), func(t *testing.T) {
			bot, session, calls := newHandlerTest(t)
			if err := bot.store.Update("guild", func(g *gamemodel.Game) error { return nil }); err != nil {
				t.Fatal(err)
			}
			before := gameJSON(t, bot.store.games["guild"])
			path := filepath.Join(bot.store.dir, "guild.json")
			disk, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			old := http.DefaultClient
			t.Cleanup(func() { http.DefaultClient = old })
			http.DefaultClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) { return fakeHTTPResponse(200, payload), nil })}
			i := commandInteraction("upload")
			setAttachment(i, "https://attachment.test/config")
			bot.onInteraction(session, i)
			assertInteractionResponses(t, *calls, true, "Error")
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(after, disk) || gameJSON(t, bot.store.games["guild"]) != before {
				t.Fatal("invalid upload replaced existing game")
			}
		})
	}
}
