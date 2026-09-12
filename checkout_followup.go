package main

import (
	"context"
	"fmt"
	"net/url"
	"time"
)

type Checkout struct {
	OrderID         string `json:"order_id"`
	Paid            bool   `json:"paid"`
	Fulfilled       bool   `json:"fulfilled"`
	ReceiptSent     bool   `json:"receipt_sent"`
	CustomerUpdated bool   `json:"customer_updated"`
	DelayHours      int    `json:"delay_hours"`
}

type FollowUpDecision struct {
	Schedule bool
	Reason   string
}

func DecideFollowUp(checkout Checkout) FollowUpDecision {
	switch {
	case checkout.OrderID == "":
		return FollowUpDecision{Reason: "order id is required"}
	case checkout.DelayHours < 1:
		return FollowUpDecision{Reason: "delay must be at least one hour"}
	case !checkout.Paid:
		return FollowUpDecision{Reason: "payment is pending"}
	case !checkout.Fulfilled:
		return FollowUpDecision{Reason: "fulfillment is pending"}
	case !checkout.ReceiptSent:
		return FollowUpDecision{Reason: "receipt is pending"}
	case checkout.CustomerUpdated:
		return FollowUpDecision{Reason: "customer is already updated"}
	default:
		return FollowUpDecision{Schedule: true, Reason: "follow-up scheduled"}
	}
}

type FollowUpService struct {
	client  *InfraiClient
	baseURL string
	now     func() time.Time
}

func (s *FollowUpService) Schedule(ctx context.Context, checkout Checkout) (string, time.Time, error) {
	decision := DecideFollowUp(checkout)
	if !decision.Schedule {
		return "", time.Time{}, fmt.Errorf("cannot schedule: %s", decision.Reason)
	}
	runAt := s.now().UTC().Add(time.Duration(checkout.DelayHours) * time.Hour)
	task, err := url.Parse(s.baseURL + "/followups/order-update")
	if err != nil {
		return "", time.Time{}, err
	}
	query := task.Query()
	query.Set("order_id", checkout.OrderID)
	task.RawQuery = query.Encode()
	jobID, err := s.client.CronCreate(ctx, runAt, task.String(), "order-followup:"+checkout.OrderID)
	return jobID, runAt, err
}

func (s *FollowUpService) PublishCustomerUpdate(ctx context.Context, orderID string) error {
	payload := map[string]string{
		"order_id": orderID,
		"event":    "customer_order_update_requested",
	}
	return s.client.QueuePublish(ctx, "customer-updates", payload, "customer-update:"+orderID)
}
