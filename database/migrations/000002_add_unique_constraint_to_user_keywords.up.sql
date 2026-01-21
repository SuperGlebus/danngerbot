DELETE FROM user_keywords a
    USING user_keywords b
WHERE a.ctid < b.ctid
  AND a.tg_id = b.tg_id
  AND a.keyword = b.keyword;

ALTER TABLE user_keywords ADD CONSTRAINT unique_tg_keyword UNIQUE (tg_id, keyword);
