package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

const infraiBaseURL = "https://api.infrai.cc"

type InfraiClient struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
	Sleep   func(context.Context, time.Duration) error
}

type InfraiError struct {
	Status int
	Code   string
	Detail any
}

func (e *InfraiError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("infrai request rejected: %s", e.Code)
	}
	return "infrai request rejected"
}

type envelope struct {
	OK       bool            `json:"ok"`
	Data     json.RawMessage `json:"data"`
	Error    json.RawMessage `json:"error"`
	Metadata json.RawMessage `json:"metadata"`
}

type errorBody struct {
	Code string `json:"code"`
}

type cronCreateResponse struct {
	JobID string `json:"job_id"`
}

func NewInfraiClient(key string) *InfraiClient {
	return &InfraiClient{
		BaseURL: infraiBaseURL,
		APIKey:  key,
		HTTP:    &http.Client{Timeout: 15 * time.Second},
		Sleep: func(ctx context.Context, d time.Duration) error {
			timer := time.NewTimer(d)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-timer.C:
				return nil
			}
		},
	}
}

func (c *InfraiClient) CronCreate(ctx context.Context, runAt time.Time, taskURL, idempotencyKey string) (string, error) {
	var data cronCreateResponse
	err := c.write(ctx, http.MethodPost, "/v1/cron/create", map[string]string{
		"run_at": runAt.UTC().Format(time.RFC3339),
		"task":   taskURL,
	}, idempotencyKey, &data)
	if err != nil {
		return "", err
	}
	if data.JobID == "" {
		return "", errors.New("infrai response omitted job_id")
	}
	return data.JobID, nil
}

func (c *InfraiClient) QueuePublish(ctx context.Context, queue string, payload any, idempotencyKey string) error {
	return c.write(ctx, http.MethodPost, "/v1/queue/publish", map[string]any{
		"queue":   queue,
		"payload": payload,
	}, idempotencyKey, nil)
}

func (c *InfraiClient) write(ctx context.Context, method, path string, body any, idempotencyKey string, out any) error {
	encoded, err := json.Marshal(body)
	if err != nil {
		return err
	}

	for attempt := 0; attempt < 4; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, bytes.NewReader(encoded))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", idempotencyKey)

		res, err := c.HTTP.Do(req)
		if err != nil {
			return fmt.Errorf("infrai transport: %w", err)
		}
		raw, readErr := io.ReadAll(res.Body)
		res.Body.Close()
		if readErr != nil {
			return fmt.Errorf("read infrai response: %w", readErr)
		}

		var env envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			return fmt.Errorf("decode infrai envelope: %w", err)
		}
		if !env.OK {
			if res.StatusCode == http.StatusTooManyRequests && attempt < 3 {
				if err := c.Sleep(ctx, retryDelay(res.Header.Get("Retry-After"), attempt)); err != nil {
					return err
				}
				continue
			}
			var detail any
			_ = json.Unmarshal(env.Error, &detail)
			var parsed errorBody
			_ = json.Unmarshal(env.Error, &parsed)
			return &InfraiError{Status: res.StatusCode, Code: parsed.Code, Detail: detail}
		}
		if res.StatusCode >= 500 {
			return fmt.Errorf("infrai transport status %d", res.StatusCode)
		}
		if out != nil && len(env.Data) > 0 && string(env.Data) != "null" {
			if err := json.Unmarshal(env.Data, out); err != nil {
				return fmt.Errorf("decode infrai data: %w", err)
			}
		}
		return nil
	}
	return errors.New("infrai retry budget exhausted")
}

func retryDelay(header string, attempt int) time.Duration {
	if seconds, err := strconv.Atoi(header); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second
	}
	return time.Second * time.Duration(1<<attempt)
}
