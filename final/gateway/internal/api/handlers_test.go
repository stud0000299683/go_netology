package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"gateway/internal/userid"
	ledgerv1 "gateway/ledger/v1"
)

const testSecret = "test-secret"

func TestAuthAndTransaction(t *testing.T) {
	ledger := &fakeLedger{}
	handler := New(fakeAuth{}, ledger, testSecret).Handler()

	req := httptest.NewRequest(http.MethodPost, "/api/transactions", strings.NewReader(`{"amount":10,"category":"еда","date":"2025-09-10"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("без токена код = %d, тело = %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader(`{"email":"a@b.co","password":"secret1"}`))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), "token-1") {
		t.Fatalf("регистрация код = %d, тело = %s", rec.Code, rec.Body.String())
	}

	body := `{"amount":450,"category":"еда","description":"ланч","date":"2025-09-10"}`
	req = httptest.NewRequest(http.MethodPost, "/api/transactions", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+testToken(t, 7))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("трата код = %d, тело = %s", rec.Code, rec.Body.String())
	}
	if ledger.userID != 7 {
		t.Fatalf("в ledger ушёл пользователь %d", ledger.userID)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/transactions", strings.NewReader(`{"amount":1,"category":"over","date":"2025-09-10"}`))
	req.Header.Set("Authorization", "Bearer "+testToken(t, 7))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "превышен бюджет") {
		t.Fatalf("лимит код = %d, тело = %s", rec.Code, rec.Body.String())
	}
}

func TestReportAndPing(t *testing.T) {
	handler := New(fakeAuth{}, &fakeLedger{}, testSecret).Handler()

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "pong" {
		t.Fatalf("ping = %d %q", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/reports?from=2025-09-01&to=2025-09-30", nil)
	req.Header.Set("Authorization", "Bearer "+testToken(t, 3))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("отчёт код = %d, тело = %s", rec.Code, rec.Body.String())
	}
	var report ReportResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Total != 450 || len(report.Categories) != 1 || report.Categories[0].Percent != 9 {
		t.Fatalf("отчёт = %+v", report)
	}
}

type fakeAuth struct{}

func (fakeAuth) Register(context.Context, string, string) (string, error) {
	return "token-1", nil
}

func (fakeAuth) Login(context.Context, string, string) (string, error) {
	return "token-1", nil
}

type fakeLedger struct {
	userID int64
}

func (f *fakeLedger) AddTransaction(ctx context.Context, req *ledgerv1.CreateTransactionRequest) (*ledgerv1.Transaction, error) {
	id, _ := userid.From(ctx)
	f.userID = id
	if req.GetCategory() == "over" {
		return nil, status.Error(codes.FailedPrecondition, "превышен бюджет")
	}
	return &ledgerv1.Transaction{
		Id:          1,
		Amount:      req.GetAmount(),
		Category:    req.GetCategory(),
		Description: req.GetDescription(),
		Date:        req.GetDate(),
	}, nil
}

func (f *fakeLedger) ListTransactions(context.Context, *ledgerv1.ListTransactionsRequest) (*ledgerv1.ListTransactionsResponse, error) {
	return &ledgerv1.ListTransactionsResponse{}, nil
}

func (f *fakeLedger) SetBudget(context.Context, *ledgerv1.CreateBudgetRequest) (*ledgerv1.Budget, error) {
	return &ledgerv1.Budget{}, nil
}

func (f *fakeLedger) ListBudgets(context.Context) (*ledgerv1.ListBudgetsResponse, error) {
	return &ledgerv1.ListBudgetsResponse{}, nil
}

func (f *fakeLedger) GetReport(context.Context, *ledgerv1.ReportRequest) (*ledgerv1.Report, error) {
	return &ledgerv1.Report{
		From:  "2025-09-01",
		To:    "2025-09-30",
		Total: 450,
		Categories: []*ledgerv1.CategoryReport{{
			Category: "еда",
			Spent:    450,
			Limit:    5000,
			Percent:  9,
		}},
	}, nil
}

func (f *fakeLedger) ImportCSV(context.Context, []byte) (*ledgerv1.ImportSummary, error) {
	return &ledgerv1.ImportSummary{}, nil
}

func (f *fakeLedger) ExportCSV(context.Context, *ledgerv1.ExportCSVRequest) (*ledgerv1.ExportCSVResponse, error) {
	return &ledgerv1.ExportCSVResponse{Content: []byte("amount,category,description,date\n")}, nil
}

func testToken(t *testing.T, id int64) string {
	t.Helper()
	raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(id, 10),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
