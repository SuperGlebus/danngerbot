// internal/usecases/message_processor.go
package usecases

import (
	"DangerBot/internal/interfaces"
	"context"
	"fmt"
	"log"
	"strings"
	"sync"

	"github.com/gotd/td/tg"
)

type messageProcessor struct {
	bot            interfaces.BotClient
	repo           interfaces.TgRepo
	targetChannels map[int64]struct{}
}

func NewMessageProcessor(bot interfaces.BotClient, repo interfaces.TgRepo, targetChannels map[int64]struct{}) *messageProcessor {
	return &messageProcessor{
		repo:           repo,
		bot:            bot,
		targetChannels: targetChannels,
	}
}

func (p *messageProcessor) ProcessNewChannelMessage(ctx context.Context, msg *tg.Message, channelTitle string) error {
	peer := msg.GetPeerID()
	if channelPeer, ok := peer.(*tg.PeerChannel); ok {
		if _, ok := p.targetChannels[channelPeer.ChannelID]; !ok {
			return nil
		}
	}
	err := p.SendToAllWhoNeeds(ctx, msg, channelTitle)
	if err != nil {
		return err
	}
	return nil
}

func (p *messageProcessor) SendToAllWhoNeeds(ctx context.Context, msg *tg.Message, channelTitle string) error {
	allUsers, err := p.repo.GetAllUsers(ctx)
	if err != nil {
		log.Printf("Ошибка получения всех пользователей: %v", err)
		return err
	}
	errCh := make(chan error)
	var wg sync.WaitGroup
	wg.Add(len(allUsers))
	for _, user := range allUsers {
		go func(userID int64) {
			defer wg.Done()
			if err := p.checkKeywordsForUser(ctx, userID, msg, channelTitle); err != nil {
				errCh <- fmt.Errorf("ошибка отправки сообщения пользователю %d: %v", userID, err)
			}
		}(user)
	}
	go func() {
		wg.Wait()
		close(errCh)
	}()
	for err := range errCh {
		if err != nil {
			return err
		}
	}
	return nil
}

func (p *messageProcessor) checkKeywordsForUser(ctx context.Context, userId int64, msg *tg.Message, channelTitle string) error {
	kwords, err := p.repo.GetKeywordsByUserId(ctx, userId)
	if err != nil {
		log.Printf("Ошибка получения ключевых слов: %v", err)
		return err
	}
	if len(kwords) == 0 {
		return nil
	}
	lmsg := strings.ToLower(msg.Message)
	for _, kw := range kwords {
		if strings.Contains(lmsg, kw.Keyword) {
			notification := fmt.Sprintf("%s:%s", channelTitle, msg.Message)
			return p.bot.SendMessage(ctx, userId, notification)
		}
	}
	return nil
}
