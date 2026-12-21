-- У старых запросов предпочтение не сохранялось. Считаем его равным значению по умолчанию.
ALTER TABLE hold_groups ADD COLUMN prefer_row bigint NOT NULL DEFAULT 1 CHECK (prefer_row >= 1);
