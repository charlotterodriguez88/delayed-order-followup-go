package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	key := os.Getenv("INFRAI_API_KEY")
	publicURL := os.Getenv("PUBLIC_BASE_URL")
	if key == "" || publicURL == "" {
		log.Fatal("INFRAI_API_KEY and PUBLIC_BASE_URL are required")
	}
	service := &FollowUpService{client: NewInfraiClient(key), baseURL: publicURL, now: time.Now}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /checkouts", scheduleCheckoutHandler(service))
	mux.HandleFunc("POST /followups/order-update", publishFollowUpHandler(service))
	log.Printf("checkout follow-up service listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}

func scheduleCheckoutHandler(service *FollowUpService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var checkout Checkout
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&checkout); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid checkout"})
			return
		}
		decision := DecideFollowUp(checkout)
		if !decision.Schedule {
			writeJSON(w, http.StatusUnprocessableEntity, decision)
			return
		}
		jobID, runAt, err := service.Schedule(r.Context(), checkout)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"job_id": jobID, "run_at": runAt, "decision": decision.Reason})
	}
}

func publishFollowUpHandler(service *FollowUpService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		orderID := r.URL.Query().Get("order_id")
		if orderID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "order_id is required"})
			return
		}
		if err := service.PublishCustomerUpdate(r.Context(), orderID); err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]string{"order_id": orderID, "status": "queued"})
	}
}

func writeServiceError(w http.ResponseWriter, err error) {
	var infraiErr *InfraiError
	if errors.As(err, &infraiErr) && infraiErr.Status >= 400 && infraiErr.Status < 500 {
		writeJSON(w, infraiErr.Status, map[string]any{"error": infraiErr.Detail})
		return
	}
	writeJSON(w, http.StatusBadGateway, map[string]string{"error": "dependency request failed"})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
