package ledgerclient

import "testing"

func TestDialTargetUsesPassthrough(t *testing.T) {
	if got := dialTarget("ledger:50051"); got != "passthrough:///ledger:50051" {
		t.Fatalf("target = %s", got)
	}
	if got := dialTarget("passthrough:///localhost:50051"); got != "passthrough:///localhost:50051" {
		t.Fatalf("target = %s", got)
	}
}
