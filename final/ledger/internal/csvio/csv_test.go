package csvio

import (
	"strings"
	"testing"
	"time"
)

func TestParseCommaAndSemicolon(t *testing.T) {
	comma := []byte("amount,category,description,date\n450,еда,ланч,2025-09-10\n")
	got, err := Parse(comma)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Rows) != 1 || got.Rows[0].Tx.Amount != 450 || got.Rows[0].Tx.Category != "еда" {
		t.Fatalf("строки = %+v", got.Rows)
	}

	bank := []byte("дата;сумма;категория;описание\n10.09.2025;450,50;еда;ланч\n")
	got, err = Parse(bank)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Rows) != 1 || got.Rows[0].Tx.Amount != 450.50 {
		t.Fatalf("банковская строка = %+v", got.Rows)
	}
	want := time.Date(2025, 9, 10, 0, 0, 0, 0, time.UTC)
	if !got.Rows[0].Tx.Date.Equal(want) {
		t.Fatalf("дата = %s", got.Rows[0].Tx.Date)
	}
}

func TestParseRowErrorAndFormat(t *testing.T) {
	raw := []byte("amount,category,description,date\n0,еда,пусто,2025-09-10\n10,еда,ок,2025-09-11\n")
	got, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Rows) != 1 || len(got.Errors) != 1 || got.Errors[0].Line != 2 {
		t.Fatalf("разбор = %+v", got)
	}
	if _, err := Parse([]byte("")); err == nil {
		t.Fatal("пустой файл должен быть отклонён")
	}
	if _, err := Parse([]byte("name,value\n")); err == nil {
		t.Fatal("файл без нужных колонок должен быть отклонён")
	}

	text := string(Format(nil))
	if !strings.Contains(text, "amount,category,description,date") {
		t.Fatalf("заголовок = %q", text)
	}
}
