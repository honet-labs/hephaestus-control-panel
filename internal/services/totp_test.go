package services

import (
	"testing"
	"time"
)

func TestTOTPRoundTripAndReplayWindow(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	step := time.Now().Unix() / totpPeriod
	code, err := TOTPCode(secret, step)
	if err != nil {
		t.Fatal(err)
	}
	if len(code) != 6 {
		t.Fatalf("expected 6-digit code, got %q", code)
	}
	gotStep, ok := VerifyTOTP(secret, code)
	if !ok || gotStep != step {
		t.Fatalf("expected valid code at step %d, got step=%d ok=%v", step, gotStep, ok)
	}
	if _, ok := VerifyTOTP(secret, "000000"); ok {
		t.Fatal("wrong code must be rejected")
	}
}
