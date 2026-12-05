package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"sync"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	ledgerv1 "gateway/ledger/v1"
)

const (
	defaultBulkWorkers = 4
	maxBulkWorkers     = 32
)

type bulkItem struct {
	index int
	req   *ledgerv1.CreateTransactionRequest
}

type bulkResult struct {
	index int
	err   error
}

// handleBulkTransactions принимает массив расходов.
// Отдельного RPC для пакета нет: каждый элемент уходит в AddTransaction.
func (a *API) handleBulkTransactions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err := r.Context().Err(); err != nil {
		writeAPIError(w, err, "импорт прерван")
		return
	}

	workers := defaultBulkWorkers
	if raw := r.URL.Query().Get("workers"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			writeError(w, http.StatusBadRequest, "workers must be a positive integer")
			return
		}
		workers = parsed
	}

	var requests []CreateTransactionRequest
	if err := json.NewDecoder(r.Body).Decode(&requests); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}

	summary := BulkImportResponse{Errors: []BulkImportError{}}
	items := make([]bulkItem, 0, len(requests))
	for i, req := range requests {
		protoReq, err := req.ToProto()
		if err != nil {
			summary.Rejected++
			summary.Errors = append(summary.Errors, BulkImportError{Index: i, Error: err.Error()})
			continue
		}
		items = append(items, bulkItem{index: i, req: protoReq})
	}

	imported, err := a.importTransactions(r.Context(), items, workers)
	if err != nil {
		writeAPIError(w, err, "не удалось импортировать транзакции")
		return
	}
	summary.Accepted += imported.Accepted
	summary.Rejected += imported.Rejected
	summary.Errors = append(summary.Errors, imported.Errors...)
	sort.Slice(summary.Errors, func(i, j int) bool {
		return summary.Errors[i].Index < summary.Errors[j].Index
	})
	writeJSON(w, http.StatusOK, summary)
}

func (a *API) importTransactions(ctx context.Context, items []bulkItem, workers int) (BulkImportResponse, error) {
	summary := BulkImportResponse{Errors: []BulkImportError{}}
	if len(items) == 0 {
		return summary, nil
	}
	if workers < 1 {
		workers = defaultBulkWorkers
	}
	if workers > maxBulkWorkers {
		workers = maxBulkWorkers
	}
	if workers > len(items) {
		workers = len(items)
	}

	jobs := make(chan bulkItem, len(items))
	results := make(chan bulkResult, len(items))

	var workersWG sync.WaitGroup
	for i := 0; i < workers; i++ {
		workersWG.Add(1)
		go func() {
			defer workersWG.Done()
			for item := range jobs {
				if ctx.Err() != nil {
					return
				}
				_, err := a.ledger.AddTransaction(ctx, item.req)
				if ctx.Err() != nil {
					return
				}
				results <- bulkResult{index: item.index, err: err}
			}
		}()
	}

	go func() {
		defer close(jobs)
		for _, item := range items {
			select {
			case <-ctx.Done():
				return
			case jobs <- item:
			}
		}
	}()

	go func() {
		workersWG.Wait()
		close(results)
	}()

	var fatalErr error
	for result := range results {
		if result.err != nil && isFatalStatus(result.err) {
			if fatalErr == nil {
				fatalErr = result.err
			}
			continue
		}
		if result.err != nil {
			summary.Rejected++
			summary.Errors = append(summary.Errors, BulkImportError{
				Index: result.index,
				Error: itemErrorText(result.err),
			})
			continue
		}
		summary.Accepted++
	}
	if fatalErr != nil {
		return summary, fatalErr
	}
	if err := ctx.Err(); err != nil {
		return summary, err
	}
	return summary, nil
}

func isFatalStatus(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return true
	}
	st, ok := status.FromError(err)
	if !ok {
		return false
	}
	return st.Code() == codes.DeadlineExceeded || st.Code() == codes.Canceled
}

func itemErrorText(err error) string {
	st, ok := status.FromError(err)
	if !ok {
		return err.Error()
	}
	switch st.Code() {
	case codes.FailedPrecondition, codes.Aborted:
		return "budget exceeded"
	default:
		if st.Message() != "" {
			return st.Message()
		}
		return err.Error()
	}
}
