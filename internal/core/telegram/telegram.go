package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
)

const (
	apiBase     = "https://api.telegram.org/bot"
	pollTimeout = 25 // seconds passed to Telegram's long-poll timeout param
	httpTimeout = 30 * time.Second
)

// Bot sends knock notifications and long-polls for inline-button confirmations.
// Polling is active only while a knock window is open — never at idle.
type Bot struct {
	token      string
	chatID     int64
	httpClient *http.Client
	log        *logging.Logger
}

func NewBot(token string, chatID int64, log *logging.Logger) *Bot {
	return &Bot{
		token:      token,
		chatID:     chatID,
		httpClient: &http.Client{Timeout: httpTimeout},
		log:        log,
	}
}

// KnockNotification bundles the channels returned by SendKnockNotification.
type KnockNotification struct {
	// ConfirmCh receives once when the operator taps the confirm button.
	ConfirmCh <-chan struct{}
	// Cancel terminates the long-poll goroutine early (call on session success or cleanup).
	Cancel context.CancelFunc
}

// SendKnockNotification sends an inline-button alert to the configured chat and
// starts a bounded long-poll goroutine. The goroutine runs for at most windowTTL
// and exits early if Cancel is called. Callers must always call Cancel to avoid leaks.
func (b *Bot) SendKnockNotification(ctx context.Context, ip, timestamp string, windowTTL time.Duration) (*KnockNotification, error) {
	callbackToken := fmt.Sprintf("knock:%s:%s", ip, timestamp)

	_ = b.sendChatAction(ctx) // typing indicator — best-effort

	msgID, err := b.sendMessage(ctx, ip, timestamp, callbackToken)
	if err != nil {
		return nil, err
	}

	confirmCh := make(chan struct{}, 1)
	pollCtx, cancel := context.WithTimeout(context.Background(), windowTTL)

	go b.pollForConfirmation(pollCtx, callbackToken, ip, msgID, confirmCh)

	return &KnockNotification{
		ConfirmCh: confirmCh,
		Cancel:    cancel,
	}, nil
}

// sendChatAction sends a "typing" indicator to the chat — shows animation before the message arrives.
func (b *Bot) sendChatAction(ctx context.Context) error {
	endpoint := fmt.Sprintf("%s%s/sendChatAction", apiBase, b.token)
	body := map[string]any{
		"chat_id": b.chatID,
		"action":  "typing",
	}
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

// sendMessage sends the knock notification with an inline confirm button and returns the message ID.
func (b *Bot) sendMessage(ctx context.Context, ip, timestamp, callbackToken string) (int64, error) {
	endpoint := fmt.Sprintf("%s%s/sendMessage", apiBase, b.token)

	ts, _ := strconv.ParseInt(timestamp, 10, 64)
	timeStr := time.Unix(ts, 0).UTC().Format("15:04:05 UTC")

	body := map[string]any{
		"chat_id":    b.chatID,
		"text":       fmt.Sprintf("🔐 *Knock received*\n\nIP: `%s`\nTime: `%s`\n\nTap to confirm login:", ip, timeStr),
		"parse_mode": "Markdown",
		"reply_markup": map[string]any{
			"inline_keyboard": [][]map[string]string{
				{{"text": "✅ Confirm Login", "callback_data": callbackToken}},
			},
		},
	}

	data, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("telegram: sendMessage returned %d", resp.StatusCode)
	}

	var result struct {
		OK     bool `json:"ok"`
		Result struct {
			MessageID int64 `json:"message_id"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return 0, err
	}
	return result.Result.MessageID, nil
}

// editMessage replaces a message's text and removes all inline buttons.
func (b *Bot) editMessage(ctx context.Context, messageID int64, text string) {
	endpoint := fmt.Sprintf("%s%s/editMessageText", apiBase, b.token)
	body := map[string]any{
		"chat_id":      b.chatID,
		"message_id":   messageID,
		"text":         text,
		"parse_mode":   "Markdown",
		"reply_markup": map[string]any{"inline_keyboard": [][]map[string]string{}},
	}
	data, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.httpClient.Do(req)
	if err != nil {
		return
	}
	resp.Body.Close()
}

// AnswerCallback clears the inline-button spinner in Telegram after confirmation.
func (b *Bot) AnswerCallback(ctx context.Context, callbackQueryID string) error {
	endpoint := fmt.Sprintf("%s%s/answerCallbackQuery", apiBase, b.token)
	params := url.Values{"callback_query_id": {callbackQueryID}}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"?"+params.Encode(), nil)
	if err != nil {
		return err
	}

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

// pollForConfirmation long-polls getUpdates until the expected callbackToken is
// received or the context deadline fires. Edits the message on both outcomes.
func (b *Bot) pollForConfirmation(ctx context.Context, callbackToken, ip string, messageID int64, confirmCh chan<- struct{}) {
	var offset int64

	for {
		select {
		case <-ctx.Done():
			bgCtx := context.Background()
			if ctx.Err() == context.DeadlineExceeded {
				b.editMessage(bgCtx, messageID, fmt.Sprintf("❌ *Login request expired*\n\nIP: `%s`\n\nNo confirmation within 30 seconds.", ip))
			}
			return
		default:
		}

		updates, err := b.getUpdates(ctx, offset, pollTimeout)
		if err != nil {
			return
		}

		for _, u := range updates {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			if u.CallbackQuery != nil && u.CallbackQuery.Data == callbackToken {
				_ = b.AnswerCallback(ctx, u.CallbackQuery.ID)
				b.editMessage(ctx, messageID, fmt.Sprintf("✅ *Login confirmed*\n\nIP: `%s`\n\nSession window open.", ip))
				select {
				case confirmCh <- struct{}{}:
				default:
				}
				return
			}
		}
	}
}

type update struct {
	UpdateID      int64          `json:"update_id"`
	CallbackQuery *callbackQuery `json:"callback_query,omitempty"`
}

type callbackQuery struct {
	ID   string `json:"id"`
	Data string `json:"data"`
}

func (b *Bot) getUpdates(ctx context.Context, offset int64, timeoutSecs int) ([]update, error) {
	endpoint := fmt.Sprintf("%s%s/getUpdates", apiBase, b.token)
	params := url.Values{
		"timeout":         {strconv.Itoa(timeoutSecs)},
		"offset":          {strconv.FormatInt(offset, 10)},
		"allowed_updates": {`["callback_query"]`},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result struct {
		OK     bool     `json:"ok"`
		Result []update `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	return result.Result, nil
}
