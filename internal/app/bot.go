package app

import (
	"log/slog"
	"sync"
	"time"

	"github.com/heartmarshall/my-english-bot/internal/client"
	"github.com/heartmarshall/my-english-bot/internal/config"
	tele "gopkg.in/telebot.v3"
)

type pendingInbox struct {
	Word           string
	WaitingContext bool
}

type Bot struct {
	tg        *tele.Bot
	client    *client.BackendClient
	log       *slog.Logger
	pending   map[int64]pendingInbox
	pendingMu sync.Mutex
}

func NewBot(cfg *config.Config, backendClient *client.BackendClient, log *slog.Logger) (*Bot, error) {
	if log == nil {
		log = slog.Default()
	}

	pref := tele.Settings{
		Token:  cfg.TelegramToken,
		Poller: &tele.LongPoller{Timeout: 10 * time.Second},
	}

	b, err := tele.NewBot(pref)
	if err != nil {
		log.Error("failed to create telegram bot", "error", err)
		return nil, err
	}

	bot := &Bot{
		tg:      b,
		client:  backendClient,
		log:     log,
		pending: make(map[int64]pendingInbox),
	}

	if b.Me != nil {
		log.Info("telegram bot created", "bot_username", b.Me.Username, "bot_id", b.Me.ID)
	} else {
		log.Info("telegram bot created")
	}
	bot.registerHandlers()

	return bot, nil
}

func (b *Bot) Start() {
	b.log.Info("bot started, polling for updates")
	b.tg.Start()
}

func (b *Bot) registerHandlers() {
	// Команда /start — приветственное сообщение
	b.tg.Handle("/start", func(c tele.Context) error {
		user := c.Sender()
		username := user.Username
		if username == "" {
			username = user.FirstName
		}
		firstName := user.FirstName
		if firstName == "" {
			firstName = username
		}

		b.log.Info("handling /start",
			"user_id", user.ID,
			"username", username,
			"chat_id", c.Chat().ID,
			"chat_type", c.Chat().Type,
		)

		welcome := "👋 Hello, " + firstName + "!\n\n" +
			"I'm your English helper bot. Send me any English word or phrase, and I'll save it to your Inbox so you can learn and review it later.\n\n" +
			"Just type or paste the word or phrase — no commands needed."

		err := c.Send(welcome)
		if err != nil {
			b.log.Error("failed to send /start response", "error", err, "user_id", user.ID)
			return err
		}

		b.log.Debug("responded to /start", "user_id", user.ID)
		return nil
	})

	// Inline-кнопки для выбора: добавить контекст или отправить как есть
	selector := b.tg.NewMarkup()
	btnAddCtx := selector.Data("📝 Add context", "inbox_add_ctx")
	btnSendAsIs := selector.Data("✅ Send as is", "inbox_send_as_is")
	selector.Inline(selector.Row(btnAddCtx, btnSendAsIs))

	// Callback: отправить слово без контекста
	b.tg.Handle(&btnSendAsIs, func(c tele.Context) error {
		user := c.Sender()
		username := b.username(user)
		b.pendingMu.Lock()
		p, ok := b.pending[user.ID]
		delete(b.pending, user.ID)
		b.pendingMu.Unlock()
		if !ok || p.Word == "" {
			_ = c.Respond(&tele.CallbackResponse{Text: "Session expired. Send the word again."})
			return nil
		}
		_ = c.Respond()
		err := b.client.AddToInbox(p.Word, username, "")
		if err != nil {
			b.log.Error("failed to save to inbox", "error", err, "user_id", user.ID)
			_ = c.Send("❌ Failed to save. Please try again later.")
			return err
		}
		b.log.Info("saved to inbox successfully", "user_id", user.ID, "username", username)
		noButtons := &tele.ReplyMarkup{InlineKeyboard: [][]tele.InlineButton{}}
		_, _ = b.tg.Edit(c.Message(), "✅ Saved to Inbox!", noButtons)
		return nil
	})

	// Callback: запросить контекст у пользователя
	b.tg.Handle(&btnAddCtx, func(c tele.Context) error {
		user := c.Sender()
		b.pendingMu.Lock()
		p, ok := b.pending[user.ID]
		if ok && p.Word != "" {
			b.pending[user.ID] = pendingInbox{Word: p.Word, WaitingContext: true}
		}
		b.pendingMu.Unlock()
		_ = c.Respond()
		if !ok || p.Word == "" {
			_ = c.Send("Session expired. Send the word again.")
			return nil
		}
		noButtons := &tele.ReplyMarkup{InlineKeyboard: [][]tele.InlineButton{}}
		_, _ = b.tg.Edit(c.Message(), "📝 Send me the context (example sentence or short note):", noButtons)
		return nil
	})

	// Обработка любого текста
	b.tg.Handle(tele.OnText, func(c tele.Context) error {
		text := c.Text()
		user := c.Sender()
		username := b.username(user)

		b.log.Info("received text message",
			"user_id", user.ID,
			"username", username,
			"chat_id", c.Chat().ID,
			"message_id", c.Message().ID,
			"text_length", len(text),
			"text_preview", truncate(text, 100),
		)

		b.pendingMu.Lock()
		p, hasPending := b.pending[user.ID]
		if hasPending && p.WaitingContext {
			word := p.Word
			delete(b.pending, user.ID)
			b.pendingMu.Unlock()
			// Текущее сообщение — контекст к сохранённому слову
			err := b.client.AddToInbox(word, username, text)
			if err != nil {
				b.log.Error("failed to save to inbox", "error", err, "user_id", user.ID)
				_ = c.Send("❌ Failed to save. Please try again later.")
				return err
			}
			b.log.Info("saved to inbox with context", "user_id", user.ID, "username", username)
			_ = c.Send("✅ Saved to Inbox with context!")
			return nil
		}
		b.pendingMu.Unlock()

		// Новое слово — показываем кнопки
		b.pendingMu.Lock()
		b.pending[user.ID] = pendingInbox{Word: text, WaitingContext: false}
		b.pendingMu.Unlock()

		msg := "Save \"" + truncateForUser(text, 50) + "\" to Inbox?"
		err := c.Send(msg, selector)
		if err != nil {
			b.log.Error("failed to send choice message", "error", err, "user_id", user.ID)
			return err
		}
		return nil
	})
}

func (b *Bot) username(user *tele.User) string {
	if user.Username != "" {
		return user.Username
	}
	return user.FirstName
}

// truncateForUser обрезает строку для показа пользователю (в сообщении).
func truncateForUser(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "…"
}

// truncate обрезает строку до maxLen символов для безопасного логирования.
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
