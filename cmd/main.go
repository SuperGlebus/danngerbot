package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"DangerBot/internal/config"
	"DangerBot/internal/infra"
	"DangerBot/internal/usecases"
	"DangerBot/pkg/postgres"

	"github.com/go-faster/errors"
	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/telegram/updates"
	updhook "github.com/gotd/td/telegram/updates/hook"
	"github.com/gotd/td/tg"
)

var targetChannels = map[int64]struct{}{2820362754: {}, 2915872230: {}, 3093861561: {}, 7162462375: {}, 2038964514: {}}

func main() {
	// Инициализация конфига, ctx
	cfg := config.MustLoadConfig()
	log.Println(cfg)
	ctx := context.Background()

	if err := postgres.RunMigrations(cfg); err != nil {
		log.Fatalf("Ошибка выполнения миграций: %v", err)
	}

	cl, err := postgres.NewPgxConn(ctx, cfg)
	if err != nil {
		log.Fatalf("Ошибка инициализации базы данных: %v", err)
	}
	defer cl.Close()

	repo := infra.NewTgRepo(cl)

	botClient, err := infra.NewTGBotClient(cfg.TgBotToken, repo)
	if err != nil {
		log.Fatalf("Ошибка инициализации бота: %v", err)
	}

	go func() {
		botClient.StartListening(ctx)
	}()

	msgProcessor := usecases.NewMessageProcessor(botClient, repo, targetChannels)

	dispatcher := tg.NewUpdateDispatcher()
	d := updates.New(updates.Config{Handler: dispatcher})

	dispatcher.OnNewChannelMessage(func(ctx context.Context, e tg.Entities, update *tg.UpdateNewChannelMessage) error {
		m, ok := update.Message.(*tg.Message)
		if !ok || m.Out {
			return nil
		}
		channelTitle := "Unknown Channel"
		if peer, ok := m.PeerID.(*tg.PeerChannel); ok {
			if channel, ok := e.Channels[peer.ChannelID]; ok {
				channelTitle = channel.Title
			}
		}
		return msgProcessor.ProcessNewChannelMessage(ctx, m, channelTitle)
	})

	gaps := updates.New(updates.Config{
		Handler: d,
	})

	codePrompt := func(ctx context.Context, sentCode *tg.AuthSentCode) (string, error) {
		log.Println("Введите код из Telegram: ")
		code, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(code), nil
	}

	authFlow := auth.NewFlow(
		auth.Constant(
			cfg.TgPhoneNumber,
			"", // 2FA пароль если есть
			auth.CodeAuthenticatorFunc(codePrompt),
		),
		auth.SendCodeOptions{},
	)

	// Создаём хранилище сессии в файле
	sessionStorage := &session.FileStorage{
		Path: "session.json",
	}

	client := telegram.NewClient(cfg.TgApiID, cfg.TgApiHash, telegram.Options{
		SessionStorage: sessionStorage, // Используем файловое хранилище сессии
		UpdateHandler:  gaps,
		Middlewares: []telegram.Middleware{
			updhook.UpdateHook(gaps.Handle),
		},
	})

	err = client.Run(ctx, func(ctx context.Context) error {
		// Проверяем статус авторизации
		status, err := client.Auth().Status(ctx)
		if err != nil {
			return errors.Wrap(err, "auth status")
		}

		// Если не авторизованы - запускаем flow авторизации
		if !status.Authorized {
			log.Println("Сессия не найдена, требуется авторизация...")
			if err := client.Auth().IfNecessary(ctx, authFlow); err != nil {
				return errors.Wrap(err, "auth")
			}
			log.Println("Авторизация успешна, сессия сохранена в session.json")
		} else {
			log.Println("Используется сохранённая сессия")
		}

		// Fetch user info.
		user, err := client.Self(ctx)
		if err != nil {
			return errors.Wrap(err, "call self")
		}

		log.Printf("Авторизован как: %s %s (@%s)", user.FirstName, user.LastName, user.Username)

		return gaps.Run(ctx, client.API(), user.ID, updates.AuthOptions{
			OnStart: func(ctx context.Context) {
				log.Println("Gaps started")
			},
		})
	})
	if err != nil {
		fmt.Println("ERROR: ", err.Error())
	}
}

// func main() {
// 	ctx := context.Background()
// 	// Создаём MTProto клиента для пользователя

// 	codePrompt := func(ctx context.Context, sentCode *tg.AuthSentCode) (string, error) {
// 		fmt.Print("Введите код из Telegram: ")
// 		code, err := bufio.NewReader(os.Stdin).ReadString('\n')
// 		if err != nil {
// 			return "", err
// 		}
// 		return strings.TrimSpace(code), nil
// 	}

// 	d := tg.NewUpdateDispatcher()
// 	gaps := updates.New(updates.Config{
// 		Handler: d,
// 	})

// 	authFlow := auth.NewFlow(
// 		auth.Constant(
// 			phone,
// 			"", // 2FA пароль если есть
// 			auth.CodeAuthenticatorFunc(codePrompt),
// 		),
// 		auth.SendCodeOptions{},
// 	)

// 	client := telegram.NewClient(apiID, apiHash, telegram.Options{
// 		UpdateHandler: gaps,
// 		Middlewares: []telegram.Middleware{
// 			updhook.UpdateHook(gaps.Handle),
// 		},
// 	})

// 	bot, err := tgbotapi.NewBotAPI(botToken)
// 	if err != nil {
// 		log.Fatalf("Ошибка инициализации бота: %v", err)
// 	}
// 	d.OnNewChannelMessage(func(ctx context.Context, e tg.Entities, update *tg.UpdateNewChannelMessage) error {
// 		m, ok := update.Message.(*tg.Message)
// 		if !ok || m.Out {
// 			// Outgoing message, not interesting.
// 			log.Printf("Outgoing message: %v", m)
// 			return nil
// 		}
// 		peer := m.GetPeerID()
// 		if channelPeer, ok := peer.(*tg.PeerChannel); ok {
// 			channelID := channelPeer.ChannelID
// 			_, ok := targetChannel[channelID]
// 			if !ok {
// 				return nil
// 			}

// 			log.Printf("Channel ID: %d", channelID)
// 		}
// 		re := regexp.MustCompile(`(?i)тавров|никольск|ясные зори|белгороский район|белгородской области|белгородская область|ракетная опасность`)
// 		if !re.MatchString(m.Message) {
// 			return nil
// 		}
// 		bot.Send(tgbotapi.NewMessage(1507615043, m.Message))

// 		log.Println("Channel message", "message", m.Message)
// 		return nil
// 	})

// 	// Инициализируем Bot API клиента

// 	client.Run(ctx, func(ctx context.Context) error {
// 		// Perform auth if no session is available.
// 		if err := client.Auth().IfNecessary(ctx, authFlow); err != nil {
// 			return errors.Wrap(err, "auth")
// 		}

// 		// Fetch user info.
// 		user, err := client.Self(ctx)
// 		if err != nil {
// 			return errors.Wrap(err, "call self")
// 		}

// 		return gaps.Run(ctx, client.API(), user.ID, updates.AuthOptions{
// 			OnStart: func(ctx context.Context) {
// 				log.Println("Gaps started")
// 			},
// 		})
// 	})
// }

// Получение идентификатора канала по его username
// func getInputChannel(ctx context.Context, client *telegram.Client, username string) (*tg.InputChannel, error) {
// 	res, err := client.API().ContactsResolveUsername(ctx, &tg.ContactsResolveUsernameRequest{Username: username})
// 	if err != nil {
// 		return nil, err
// 	}
// 	for _, ch := range res.Chats {
// 		if channel, ok := ch.(*tg.Channel); ok {
// 			if channel.Username == username {
// 				return &tg.InputChannel{
// 					ChannelID:  channel.ID,
// 					AccessHash: channel.AccessHash,
// 				}, nil
// 			}
// 		}
// 	}
// 	return nil, fmt.Errorf("канал %s не найден", username)
// }

// Функция пересылки сообщения из канала подписчикам через бота
// func forwardMessage(bot *tgbotapi.BotAPI, subscribers []int64, fromChannelID int64, messageID int) {
// 	for _, sub := range subscribers {
// 		msg := tgbotapi.NewForward(sub, fmt.Sprintf("-100%d", fromChannelID), messageID)
// 		_, err := bot.Send(msg)
// 		if err != nil {
// 			log.Printf("Ошибка пересылки сообщения пользователю %d: %v", sub, err)
// 		}
// 		// Небольшая задержка, чтобы избежать ограничений Telegram API
// 		time.Sleep(500 * time.Millisecond)
// 	}
// }
