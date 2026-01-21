package interfaces

import (
	"DangerBot/internal/entities"
	"context"
)

type TgRepo interface {
	GetAllUsers(ctx context.Context) ([]int64, error)
	GetTargetChatsByUserId(ctx context.Context, id int64) ([]int64, error)
	GetKeywordsByUserId(ctx context.Context, id int64) ([]entities.UserKeyword, error)
	AddKeyword(ctx context.Context, tgID int64, keyword string) error
	AddUser(ctx context.Context, tgID int64) error
	SaveKeywords(ctx context.Context, tgID int64, keywords []string) error
	DeleteKeyword(ctx context.Context, id int64) error
	GetKeywordById(ctx context.Context, id int64) (entities.UserKeyword, error)
}
