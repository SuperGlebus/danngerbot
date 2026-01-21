CREATE TABLE users (
    tg_id BIGINT PRIMARY KEY
);

CREATE TABLE user_target_chats (
    tg_id BIGINT REFERENCES users(tg_id),
    chat_id BIGINT
);

CREATE TABLE user_keywords (
    tg_id BIGINT REFERENCES users(tg_id),
    keyword TEXT
);