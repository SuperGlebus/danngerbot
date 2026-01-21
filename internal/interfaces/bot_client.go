// internal/interfaces/bot_client.go
package interfaces

import "context"

type BotClient interface {
	SendMessage(ctx context.Context, chatID int64, text string) error
	StartListening(ctx context.Context)
}
