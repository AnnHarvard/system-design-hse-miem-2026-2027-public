package domain

import (
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/nikolaysavelev/soldout/internal/booking/api"
	catalogapi "github.com/nikolaysavelev/soldout/internal/catalog/api"
)

// Групповой hold (HW1, V3): от 2 до 4 смежных мест одного ряда.
const (
	MinGroupSize = 2
	MaxGroupSize = 4
)

// SeatPos — место сектора: ряд и номер в ряду.
type SeatPos = catalogapi.SeatPos

// Group — запрос на N смежных мест.
type Group struct {
	ID             uuid.UUID
	EventID        uuid.UUID
	SectorID       uuid.UUID
	UserID         uuid.UUID
	N              int
	PreferRow      int
	IdempotencyKey string
	CreatedAt      time.Time
}

// ValidateGroupSize — N от 2 до 4.
func ValidateGroupSize(n int) error {
	if n < MinGroupSize || n > MaxGroupSize {
		return fmt.Errorf("%w: n от %d до %d, получено %d", api.ErrValidation, MinGroupSize, MaxGroupSize, n)
	}
	return nil
}

// CanHoldGroup — FR-7 для группы: у пользователя current живых hold'ов, группа добавляет n.
func CanHoldGroup(current, n int) bool { return current+n <= api.MaxTicketsPerUser }

// FindAdjacent обходит упорядоченную схему catalog с нужного ряда, затем с начала.
// Состояние поиска сбрасывается на границе ряда, при пропуске номера или занятом месте.
func FindAdjacent(seats []SeatPos, taken map[int64]bool, n, preferRow int) []int64 {
	start := sort.Search(len(seats), func(i int) bool { return seats[i].RowNo >= preferRow })
	for _, part := range [][]SeatPos{seats[start:], seats[:start]} {
		run := 0
		for i, seat := range part {
			if seat.RowNo <= 0 || taken[seat.ID] {
				run = 0
				continue
			}
			if run > 0 && (part[i-1].RowNo != seat.RowNo || part[i-1].No+1 != seat.No) {
				run = 0
			}
			run++
			if run == n {
				ids := make([]int64, n)
				for j, p := range part[i+1-n : i+1] {
					ids[j] = p.ID
				}
				return ids
			}
		}
	}
	return nil
}

// NewGroupHolds — active hold'ы группы на места seatIDs с общим group_id и сроком.
func NewGroupHolds(g Group, seatIDs []int64, now time.Time, ttl time.Duration) []Hold {
	out := make([]Hold, 0, len(seatIDs))
	for _, seatID := range seatIDs {
		h := NewHold(g.EventID, seatID, g.UserID, now, ttl)
		gid := g.ID
		h.GroupID = &gid
		out = append(out, h)
	}
	return out
}
