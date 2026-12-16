package bot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	telebot "gopkg.in/telebot.v3"

	"meeting-bot/internal/service"
)

// Bot telegram adapter service
type Bot struct {
	api     *telebot.Bot
	svc     *service.Service
	token   string
	uploads string
}

// New creates bot with long polling
func New(token string, svc *service.Service) (*Bot, error) {
	api, err := telebot.NewBot(telebot.Settings{
		Token:  token,
		Poller: &telebot.LongPoller{Timeout: 10 * time.Second},
	})
	if err != nil {
		return nil, err
	}
	bt := &Bot{api: api, svc: svc, token: token, uploads: "uploads"}
	bt.api.Handle(telebot.OnText, bt.onText)
	bt.api.Handle(telebot.OnVoice, bt.onFile)
	bt.api.Handle(telebot.OnAudio, bt.onFile)
	bt.api.Handle(telebot.OnDocument, bt.onFile)
	return bt, nil
}

// Start runs polling loop, blocks
func (bt *Bot) Start() {
	bt.api.Start()
}

// Stop stops polling
func (bt *Bot) Stop() {
	bt.api.Stop()
}

// parseCommand splits text into command name and rest
func parseCommand(text string) (string, string) {
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(text, "/")
	parts := strings.SplitN(text, " ", 2)
	name := strings.ToLower(parts[0])
	name = strings.Split(name, "@")[0] // strip @botname in groups
	arg := ""
	if len(parts) > 1 {
		arg = strings.TrimSpace(parts[1])
	}
	return name, arg
}

func (bt *Bot) user(ctx context.Context, c telebot.Context) (int64, error) {
	u, err := bt.svc.EnsureUser(ctx, c.Sender().ID)
	if err != nil {
		return 0, err
	}
	return u.ID, nil
}

func (bt *Bot) onText(c telebot.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	userID, err := bt.user(ctx, c)
	if err != nil {
		return c.Send("error: " + err.Error())
	}

	name, arg := parseCommand(c.Text())
	switch name {
	case "start":
		return c.Send("registered, send an audio file")
	case "list":
		return bt.list(ctx, c, userID)
	case "status":
		return bt.status(ctx, c, userID, arg)
	case "get":
		return bt.get(ctx, c, userID, arg)
	case "find":
		return bt.find(ctx, c, userID, arg)
	case "chat":
		return bt.chat(ctx, c, userID, arg)
	case "retry":
		return bt.retry(ctx, c, userID, arg)
	default:
		return c.Send("unknown command")
	}
}

func (bt *Bot) list(ctx context.Context, c telebot.Context, userID int64) error {
	items, err := bt.svc.List(ctx, userID)
	if err != nil {
		return c.Send(errText(err))
	}
	if len(items) == 0 {
		return c.Send("no meetings")
	}
	var b strings.Builder
	for _, it := range items {
		fmt.Fprintf(&b, "%d | %s | %s | %s\n", it.ID, it.CreatedAt.Format("2006-01-02 15:04"), it.Status, it.Summary)
	}
	return c.Send(b.String())
}

func (bt *Bot) status(ctx context.Context, c telebot.Context, userID int64, arg string) error {
	id, err := parseID(arg)
	if err != nil {
		return c.Send("usage: /status <id>")
	}
	task, err := bt.svc.Status(ctx, userID, id)
	if err != nil {
		return c.Send(errText(err))
	}
	return c.Send(fmt.Sprintf("id: %d\nstatus: %s\ncreated: %s\nupdated: %s\nerror: %s",
		id, task.Status, task.CreatedAt.Format("2006-01-02 15:04"), task.UpdatedAt.Format("2006-01-02 15:04"), task.ErrorMsg))
}

func (bt *Bot) get(ctx context.Context, c telebot.Context, userID int64, arg string) error {
	id, err := parseID(arg)
	if err != nil {
		return c.Send("usage: /get <id>")
	}
	text, err := bt.svc.Transcript(ctx, userID, id)
	if err != nil {
		return c.Send(errText(err))
	}
	return c.Send(truncate(text))
}

func (bt *Bot) find(ctx context.Context, c telebot.Context, userID int64, arg string) error {
	if arg == "" {
		return c.Send("usage: /find <keyword>")
	}
	items, err := bt.svc.Find(ctx, userID, arg)
	if err != nil {
		return c.Send(errText(err))
	}
	if len(items) == 0 {
		return c.Send("nothing found")
	}
	var b strings.Builder
	for _, it := range items {
		fmt.Fprintf(&b, "%d | %s | %s | %s\n", it.ID, it.CreatedAt.Format("2006-01-02 15:04"), it.Status, it.Snippet)
	}
	return c.Send(b.String())
}

func (bt *Bot) chat(ctx context.Context, c telebot.Context, userID int64, arg string) error {
	parts := strings.SplitN(arg, " ", 2)
	id, err := parseID(parts[0])
	if err != nil || len(parts) < 2 {
		return c.Send("usage: /chat <id> <question>")
	}
	answer, err := bt.svc.Chat(ctx, userID, id, parts[1])
	if err != nil {
		return c.Send(errText(err))
	}
	return c.Send(answer)
}

func (bt *Bot) retry(ctx context.Context, c telebot.Context, userID int64, arg string) error {
	id, err := parseID(arg)
	if err != nil {
		return c.Send("usage: /retry <id>")
	}
	if err := bt.svc.Retry(ctx, userID, id); err != nil {
		return c.Send(errText(err))
	}
	return c.Send("retry started")
}

func (bt *Bot) onFile(c telebot.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	userID, err := bt.user(ctx, c)
	if err != nil {
		return c.Send("error: " + err.Error())
	}

	msg := c.Message()
	var fileID, name string
	switch {
	case msg.Voice != nil:
		fileID, name = msg.Voice.FileID, "voice.oga"
	case msg.Audio != nil:
		fileID, name = msg.Audio.FileID, msg.Audio.FileName
	case msg.Document != nil:
		fileID, name = msg.Document.FileID, msg.Document.FileName
	default:
		return c.Send("no file")
	}

	path, err := bt.download(ctx, fileID, userID, name)
	if err != nil {
		return c.Send("download failed: " + err.Error())
	}
	meetingID, err := bt.svc.LoadMeeting(ctx, userID, path)
	if err != nil {
		return c.Send(errText(err))
	}
	return c.Send(fmt.Sprintf("meeting created, id: %d, processing", meetingID))
}

// download fetches file from telegram and saves to uploads
func (bt *Bot) download(ctx context.Context, fileID string, userID int64, name string) (string, error) {
	filePath, err := bt.getFilePath(ctx, fileID)
	if err != nil {
		return "", err
	}
	downloadURL := fmt.Sprintf("https://api.telegram.org/file/bot%s/%s", bt.token, filePath)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download status %d", resp.StatusCode)
	}

	name = filepath.Base(name)
	if name == "" || name == "." {
		name = "file"
	}
	if err := os.MkdirAll(bt.uploads, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(bt.uploads, fmt.Sprintf("%d_%d_%s", userID, time.Now().Unix(), name))
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// getFilePath calls telegram getFile API and returns file_path
func (bt *Bot) getFilePath(ctx context.Context, fileID string) (string, error) {
	apiURL := fmt.Sprintf("https://api.telegram.org/bot%s/getFile?file_id=%s", bt.token, url.QueryEscape(fileID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var result struct {
		OK     bool `json:"ok"`
		Result struct {
			FilePath string `json:"file_path"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	if !result.OK || result.Result.FilePath == "" {
		return "", fmt.Errorf("getFile failed")
	}
	return result.Result.FilePath, nil
}

func parseID(arg string) (int64, error) {
	return strconv.ParseInt(strings.TrimSpace(arg), 10, 64)
}

func truncate(s string) string {
	r := []rune(s)
	if len(r) > 4000 {
		return string(r[:4000]) + "..."
	}
	return s
}

func errText(err error) string {
	switch {
	case errors.Is(err, service.ErrMeetingNotFound):
		return "meeting not found"
	case errors.Is(err, service.ErrFileNotFound):
		return "file not found"
	case errors.Is(err, service.ErrUnsupportedFormat):
		return "unsupported format"
	case errors.Is(err, service.ErrNotReady):
		return "not ready yet"
	case errors.Is(err, service.ErrNotFailed):
		return "task is not failed"
	case errors.Is(err, service.ErrQueueFull):
		return "queue is full, try again later"
	default:
		return "error: " + err.Error()
	}
}
