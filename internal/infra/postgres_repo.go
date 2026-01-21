package infra

import (
	"DangerBot/internal/entities"
	"DangerBot/internal/interfaces"
	"context"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type pgxTgRepo struct {
	pool *pgxpool.Pool
	psql sq.StatementBuilderType
}

func NewTgRepo(pool *pgxpool.Pool) interfaces.TgRepo {
	psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
	return &pgxTgRepo{
		pool: pool,
		psql: psql,
	}
}

func (r *pgxTgRepo) GetAllUsers(ctx context.Context) ([]int64, error) {
	query := r.psql.Select("tg_id").From("users")

	sql, args, err := query.ToSql()
	if err != nil {
		return nil, err
	}

	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []int64
	for rows.Next() {
		var userID int64
		if err := rows.Scan(&userID); err != nil {
			return nil, err
		}
		users = append(users, userID)
	}
	return users, rows.Err()
}

func (r *pgxTgRepo) AddUser(ctx context.Context, tgID int64) error {
	query := r.psql.Insert("users").Columns("tg_id").Values(tgID)
	sql, args, err := query.ToSql()
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, sql, args...)
	return err
}

func (r *pgxTgRepo) AddKeyword(ctx context.Context, tgID int64, keyword string) error {
	keyword = strings.ToLower(keyword)
	query := r.psql.Insert("user_keywords").Columns("tg_id", "keyword").Values(tgID, keyword)
	sql, args, err := query.ToSql()
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, sql, args...)
	return err
}

func (r *pgxTgRepo) SaveKeywords(ctx context.Context, tgID int64, keywords []string) error {
	if len(keywords) == 0 {
		return nil
	}

	query := r.psql.Insert("user_keywords").Columns("tg_id", "keyword")
	for _, kw := range keywords {
		query = query.Values(tgID, strings.ToLower(kw))
	}

	// Добавляем ON CONFLICT DO NOTHING для игнорирования дубликатов
	query = query.Suffix("ON CONFLICT (tg_id, keyword) DO NOTHING")

	sql, args, err := query.ToSql()
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, sql, args...)
	return err
}

func (r *pgxTgRepo) GetTargetChatsByUserId(ctx context.Context, id int64) ([]int64, error) {
	query := r.psql.Select("chat_id").From("user_target_chats").Where(sq.Eq{"tg_id": id})
	sql, args, err := query.ToSql()
	if err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var chats []int64
	for rows.Next() {
		var chatID int64
		if err := rows.Scan(&chatID); err != nil {
			return nil, err
		}
		chats = append(chats, chatID)
	}
	return chats, rows.Err()
}

func (r *pgxTgRepo) GetKeywordsByUserId(ctx context.Context, id int64) ([]entities.UserKeyword, error) {
	query := r.psql.Select("keyword", "id").From("user_keywords").Where(sq.Eq{"tg_id": id})
	sql, args, err := query.ToSql()
	if err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var keywords = make([]entities.UserKeyword, 0, 20)
	for rows.Next() {
		var keyword entities.UserKeyword
		if err := rows.Scan(&keyword.Keyword, &keyword.Id); err != nil {
			return nil, err
		}
		keywords = append(keywords, keyword)
	}
	return keywords, rows.Err()
}

func (r *pgxTgRepo) DeleteKeyword(ctx context.Context, id int64) error {
	query := r.psql.Delete("user_keywords").Where(sq.Eq{"id": id})
	sql, args, err := query.ToSql()
	if err != nil {
		return err
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			tx.Rollback(ctx)
		}
	}()
	// Используем Exec, т.к. удаление не возвращает строк
	_, err = tx.Exec(ctx, sql, args...)
	if err != nil {
		tx.Rollback(ctx)
		return err
	}
	err = tx.Commit(ctx)
	if err != nil {
		return err
	}
	return nil
}

func (r *pgxTgRepo) GetKeywordById(ctx context.Context, id int64) (entities.UserKeyword, error) {
	q := r.psql.Select("keyword", "id").From("user_keywords").Where(sq.Eq{"id": id})
	sql, args, err := q.ToSql()
	if err != nil {
		return entities.UserKeyword{}, err
	}
	row := r.pool.QueryRow(ctx, sql, args...)
	var keyword entities.UserKeyword
	if err := row.Scan(&keyword.Keyword, &keyword.Id); err != nil {
		return entities.UserKeyword{}, err
	}
	return keyword, nil
}
