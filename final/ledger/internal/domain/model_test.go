package domain

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestTransactionValidate(t *testing.T) {
	day := time.Date(2025, 9, 10, 0, 0, 0, 0, time.UTC)
	if err := (Transaction{Amount: 10, Category: "еда", Date: day}).Validate(); err != nil {
		t.Fatalf("верная трата: %v", err)
	}
	cases := []Transaction{
		{Amount: 0, Category: "еда", Date: day},
		{Amount: math.NaN(), Category: "еда", Date: day},
		{Amount: 10, Category: "", Date: day},
		{Amount: 10, Category: "еда"},
	}
	for _, tx := range cases {
		if err := tx.Validate(); !errors.Is(err, ErrInvalid) {
			t.Fatalf("ожидалась ошибка проверки для %+v, получено %v", tx, err)
		}
	}
}

func TestBudgetValidate(t *testing.T) {
	if err := (Budget{Category: "еда", Limit: 100}).Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (Budget{Category: "еда", Limit: 0}).Validate(); !errors.Is(err, ErrInvalid) {
		t.Fatalf("нулевой лимит: %v", err)
	}
}
