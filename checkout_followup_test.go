package main

import "testing"

func TestDecideFollowUp(t *testing.T) {
	tests := []struct {
		name     string
		checkout Checkout
		want     FollowUpDecision
	}{
		{
			name:     "completed order needs delayed update",
			checkout: Checkout{OrderID: "ord-1042", Paid: true, Fulfilled: true, ReceiptSent: true, DelayHours: 6},
			want:     FollowUpDecision{Schedule: true, Reason: "follow-up scheduled"},
		},
		{
			name:     "wait for fulfillment",
			checkout: Checkout{OrderID: "ord-1042", Paid: true, ReceiptSent: true, DelayHours: 6},
			want:     FollowUpDecision{Reason: "fulfillment is pending"},
		},
		{
			name:     "do not duplicate customer update",
			checkout: Checkout{OrderID: "ord-1042", Paid: true, Fulfilled: true, ReceiptSent: true, CustomerUpdated: true, DelayHours: 6},
			want:     FollowUpDecision{Reason: "customer is already updated"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := DecideFollowUp(tt.checkout); got != tt.want {
				t.Fatalf("DecideFollowUp() = %#v, want %#v", got, tt.want)
			}
		})
	}
}
