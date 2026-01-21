package infra

import (
	"DangerBot/internal/interfaces"
	"context"
	"log"
	"strconv"
	"sync"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type userSession struct {
	collecting bool
	keywords   []string
	lastMsgID  int // для хранения ID последнего отправленного сообщения с ключевыми словами или деталями
}

type tgbotClient struct {
	bot      *tgbotapi.BotAPI
	repo     interfaces.TgRepo
	mu       sync.Mutex
	sessions map[int64]*userSession
}

func NewTGBotClient(botToken string, repo interfaces.TgRepo) (interfaces.BotClient, error) {
	bot, err := tgbotapi.NewBotAPI(botToken)
	if err != nil {
		return nil, err
	}
	log.Printf("Authorized on account %s", bot.Self.UserName)

	// Сбрасываем вебхуки, чтобы работал GetUpdates
	deleteWebhook := tgbotapi.DeleteWebhookConfig{DropPendingUpdates: true}
	_, _ = bot.Request(deleteWebhook)

	return &tgbotClient{
		bot:      bot,
		repo:     repo,
		sessions: make(map[int64]*userSession),
	}, nil
}

func (c *tgbotClient) SendMessage(ctx context.Context, chatID int64, text string) error {
	msg := tgbotapi.NewMessage(chatID, text)
	_, err := c.bot.Send(msg)
	return err
}

func (c *tgbotClient) StartListening(ctx context.Context) {
	updates := c.bot.GetUpdatesChan(tgbotapi.NewUpdate(0))

	for update := range updates {
		var chatID int64
		if update.CallbackQuery != nil {
			chatID = update.CallbackQuery.Message.Chat.ID
			data := update.CallbackQuery.Data
			msgID := update.CallbackQuery.Message.MessageID
			c.handleCallbackQueryWithMsgID(ctx, chatID, data, msgID, update.CallbackQuery.ID)
			continue
		}
		if update.Message == nil {
			continue
		}

		chatID = update.Message.Chat.ID

		if update.Message.IsCommand() {
			c.handleCommand(ctx, chatID, update.Message.Command())
			continue
		}
		c.mu.Lock()
		session := c.getSession(chatID)
		c.mu.Unlock()
		if session.collecting {
			c.processKeyword(ctx, chatID, update.Message.Text, session)
		} else {
			c.SendMessage(ctx, chatID, "Напишите /start чтобы начать.")
		}
	}
}

func (c *tgbotClient) getSession(chatID int64) *userSession {
	s, ok := c.sessions[chatID]
	if !ok {
		s = &userSession{}
		c.sessions[chatID] = s
	}
	return s
}

func (c *tgbotClient) handleCommand(ctx context.Context, chatID int64, command string) {
	switch command {
	case "start":
		kwrds, err := c.repo.GetKeywordsByUserId(ctx, chatID)
		if err != nil {
			if err := c.repo.AddUser(ctx, chatID); err != nil {
				log.Printf("Failed to add user: %v", err)
			}
		}
		if len(kwrds) == 0 {
			if err := c.repo.AddUser(ctx, chatID); err != nil {
				log.Printf("Failed to add user: %v", err)
			}
		}
		c.startKeywordCollection(ctx, chatID)
	case "keywords":
		c.showKeywords(ctx, chatID)
	default:
		c.SendMessage(ctx, chatID, "Неизвестная команда")
	}
}

func (c *tgbotClient) startKeywordCollection(ctx context.Context, chatID int64) {
	c.mu.Lock()
	session := c.getSession(chatID)
	session.collecting = true
	session.keywords = nil
	c.mu.Unlock()

	welcome := "Привет! Какие ключевые слова вы хотите отслеживать?\n" +
		"Отправляйте по одному слову за раз.\n" +
		"Когда закончите, нажмите кнопку \"Всё\"."

	if err := c.SendMessage(ctx, chatID, welcome); err != nil {
		log.Println(err.Error())
	}
	c.sendKeywordPrompt(chatID)
}

func (c *tgbotClient) sendKeywordPrompt(chatID int64) {
	msg := tgbotapi.NewMessage(chatID, "Введите ключевое слово или нажмите кнопку \"Всё\", чтобы закончить:")
	msg.ReplyMarkup = tgbotapi.NewReplyKeyboard(
		tgbotapi.NewKeyboardButtonRow(
			tgbotapi.NewKeyboardButton("Всё"),
		),
	)
	c.bot.Send(msg)
}

func (c *tgbotClient) processKeyword(ctx context.Context, chatID int64, text string, session *userSession) {
	if text == "Всё" {
		c.mu.Lock()
		session.collecting = false
		keywords := session.keywords
		session.keywords = nil
		c.mu.Unlock()

		if err := c.repo.SaveKeywords(ctx, chatID, keywords); err != nil {
			log.Printf("Failed to save keywords: %v", err)
			c.SendMessage(ctx, chatID, "Ошибка при сохранении ключевых слов.")
		} else {
			c.SendMessage(ctx, chatID, "Ключевые слова сохранены! Спасибо.")
		}

		removeKeyboardMsg := tgbotapi.NewMessage(chatID, "Выберите действие:")
		removeKeyboardMsg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("Добавить", "add_keyword"),
			),
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("Показать ключевые слова", "show_keywords"),
			),
		)
		c.bot.Send(removeKeyboardMsg)
	} else {
		c.mu.Lock()
		session.keywords = append(session.keywords, text)
		c.mu.Unlock()
		c.sendKeywordPrompt(chatID)
	}
}

func (c *tgbotClient) showKeywords(ctx context.Context, chatID int64) {
	keywords, err := c.repo.GetKeywordsByUserId(ctx, chatID)
	if err != nil {
		log.Printf("Failed to get keywords: %v", err)
		c.SendMessage(ctx, chatID, "Ошибка при получении ключевых слов.")
		return
	}
	if len(keywords) == 0 {
		c.SendMessage(ctx, chatID, "У вас нет сохраненных ключевых слов.")
		return
	}

	buttons := make([][]tgbotapi.InlineKeyboardButton, 0, len(keywords))
	for _, kw := range keywords {
		displayText := kw.Keyword
		if len(displayText) > 30 {
			displayText = displayText[:27] + "..."
		}
		kwId := strconv.FormatInt(kw.Id, 10)
		callbackData := "show_kw:" + kwId

		buttons = append(buttons, tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData(displayText, callbackData),
		))
	}

	buttons = append(buttons, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("Назад", "back_to_start"),
	))

	msg := tgbotapi.NewMessage(chatID, "Ваши ключевые слова:")
	msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(buttons...)

	sentMsg, err := c.bot.Send(msg)
	if err != nil {
		log.Println("Failed to send keywords list message:", err)
		return
	}

	c.mu.Lock()
	session := c.getSession(chatID)
	session.lastMsgID = sentMsg.MessageID // сохраняем ID сообщения
	c.mu.Unlock()
}

func (c *tgbotClient) showKeywordDetail(ctx context.Context, chatID int64, id int64, callbackMsgID int) {
	// Удаляем предыдущее сообщение с ключевыми словами
	c.bot.Request(tgbotapi.NewDeleteMessage(chatID, callbackMsgID))
	keyword, err := c.repo.GetKeywordById(ctx, id)
	if err != nil {
		log.Printf("Failed to get keyword: %v", err)
		c.bot.Send(tgbotapi.NewMessage(chatID, "Не удалось получить информацию о слове"))
		return
	}

	kwID := strconv.FormatInt(keyword.Id, 10)

	buttons := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Удалить", "delete_kw:"+kwID),
			tgbotapi.NewInlineKeyboardButtonData("Назад", "back_to_keywords"),
		),
	)
	msg := tgbotapi.NewMessage(chatID, "Ключевое слово: "+keyword.Keyword)
	msg.ReplyMarkup = buttons
	sentMsg, err := c.bot.Send(msg)
	if err != nil {
		log.Println("Failed to send keyword detail message:", err)
		return
	}

	c.mu.Lock()
	session := c.getSession(chatID)
	session.lastMsgID = sentMsg.MessageID // сохраняем ID нового сообщения
	c.mu.Unlock()
}

func (c *tgbotClient) deleteKeyword(ctx context.Context, chatID int64, id int64, callbackMsgID int) {
	// Удаляем сообщение с деталями
	c.bot.Request(tgbotapi.NewDeleteMessage(chatID, callbackMsgID))

	if err := c.repo.DeleteKeyword(ctx, id); err != nil {
		log.Printf("Failed to delete keyword: %v", err)
		c.SendMessage(ctx, chatID, "Ошибка при удалении ключевого слова.")
		return
	}
	c.SendMessage(ctx, chatID, "Ключевое слово удалено.")
	c.showKeywords(ctx, chatID)
}

func (c *tgbotClient) handleCallbackQueryWithMsgID(ctx context.Context, chatID int64, query string, msgID int, callbackID string) {
	// Отвечаем на callback, чтобы убрать индикатор загрузки в UI
	callbackAnswer := tgbotapi.NewCallback(callbackID, "")
	c.bot.Request(callbackAnswer)

	switch {
	case query == "add_keyword":
		// Удаляем предыдущее сообщение
		c.bot.Request(tgbotapi.NewDeleteMessage(chatID, msgID))
		c.startKeywordCollection(ctx, chatID)
	case query == "show_keywords":
		// Удаляем предыдущее сообщение
		c.bot.Request(tgbotapi.NewDeleteMessage(chatID, msgID))
		c.showKeywords(ctx, chatID)
	case query == "back_to_start":
		// Удаляем предыдущее сообщение
		c.bot.Request(tgbotapi.NewDeleteMessage(chatID, msgID))
		removeKeyboardMsg := tgbotapi.NewMessage(chatID, "Выберите действие:")
		removeKeyboardMsg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("Добавить", "add_keyword"),
			),
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("Показать ключевые слова", "show_keywords"),
			),
		)
		c.bot.Send(removeKeyboardMsg)
	case query == "back_to_keywords":
		// Удаляем текущее сообщение с деталями
		c.bot.Request(tgbotapi.NewDeleteMessage(chatID, msgID))
		c.showKeywords(ctx, chatID)
	case len(query) > 7 && query[:7] == "show_kw":
		idStr := query[8:]
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			log.Printf("Failed to parse id: %v", err)
			c.bot.Send(tgbotapi.NewMessage(chatID, "Не удалось распознать слово"))
			return
		}

		c.showKeywordDetail(ctx, chatID, id, msgID)
	case len(query) > 10 && query[:10] == "delete_kw:":
		idStr := query[10:]
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			log.Printf("Failed to parse id: %v", err)
			return
		}
		c.deleteKeyword(ctx, chatID, id, msgID)
	default:
		c.SendMessage(ctx, chatID, "Неизвестная команда.")
	}
}
