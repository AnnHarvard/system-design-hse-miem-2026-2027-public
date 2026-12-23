-- Выборка группы при отмене, повторе и оформлении заказа. Одиночные места не индексируем.
CREATE INDEX CONCURRENTLY IF NOT EXISTS holds_group_lookup ON holds (group_id, id) WHERE group_id IS NOT NULL;
