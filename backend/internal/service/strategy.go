package service

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

type Slot struct {
	From   string          `json:"from"`
	To     string          `json:"to"`
	Factor decimal.Decimal `json:"factor"`
	Off    bool            `json:"off"`
}

func Minute(value string) (int, error) {
	parts := strings.Split(value, ":")
	if len(parts) != 2 || len(parts[0]) != 2 || len(parts[1]) != 2 {
		return 0, fmt.Errorf("时段格式须为 HH:mm")
	}
	h, e1 := strconv.Atoi(parts[0])
	m, e2 := strconv.Atoi(parts[1])
	if e1 != nil || e2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, fmt.Errorf("时段值无效")
	}
	return h*60 + m, nil
}
func ValidateSlots(slots []Slot) error {
	if len(slots) == 0 || len(slots) > 48 {
		return fmt.Errorf("需要 1～48 个时段")
	}
	occupied := make([]bool, 1440)
	for _, slot := range slots {
		start, e1 := Minute(slot.From)
		end, e2 := Minute(slot.To)
		if e1 != nil || e2 != nil || start == end {
			return fmt.Errorf("时段格式无效或起止时间相同")
		}
		if !slot.Off && (!slot.Factor.IsPositive() || slot.Factor.GreaterThan(decimal.NewFromInt(10))) {
			return fmt.Errorf("出价系数须在 0～10 之间")
		}
		for minute := start; minute != end; minute = (minute + 1) % 1440 {
			if occupied[minute] {
				return fmt.Errorf("时段不能重叠")
			}
			occupied[minute] = true
		}
	}
	return nil
}
func MatchSlot(slots []Slot, now time.Time) (int, *Slot) {
	minute := now.Hour()*60 + now.Minute()
	for i := range slots {
		start, e1 := Minute(slots[i].From)
		end, e2 := Minute(slots[i].To)
		if e1 != nil || e2 != nil {
			continue
		}
		if (start < end && minute >= start && minute < end) || (start > end && (minute >= start || minute < end)) {
			return i, &slots[i]
		}
	}
	return -1, nil
}
