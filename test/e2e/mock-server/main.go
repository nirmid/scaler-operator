// in mock-server/main.go
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
)

// A simplified structure to mimic the NATS /jsz endpoint
type JetStreamJSZ struct {
	Streams map[string]StreamInfo `json:"streams"`
}
type StreamInfo struct {
	State StreamState `json:"state"`
}
type StreamState struct {
	Msgs uint64 `json:"msgs"`
}

func jszHandler(w http.ResponseWriter, r *http.Request) {
	// Read the desired queue length from an environment variable
	queueLenStr := os.Getenv("QUEUE_LENGTH")
	if queueLenStr == "" {
		queueLenStr = "1000" // Default to 0 if not set
	}

	queueLen, err := strconv.ParseUint(queueLenStr, 10, 64)
	if err != nil {
		log.Printf("Error parsing QUEUE_LENGTH: %v", err)
		http.Error(w, "Invalid QUEUE_LENGTH", http.StatusInternalServerError)
		return
	}

	// Read the subject to respond for from an environment variable
	subject := os.Getenv("SUBJECT")
	if subject == "" {
		subject = "test-subject" // Default subject
	}

	log.Printf("Serving /jsz for subject '%s' with queue length: %d", subject, queueLen)

	// Create the JSON response payload
	response := JetStreamJSZ{
		Streams: map[string]StreamInfo{
			subject: {
				State: StreamState{
					Msgs: queueLen,
				},
			},
		},
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func main() {
	http.HandleFunc("/jsz", jszHandler)
	log.Println("Mock NATS /jsz server starting on :8080")
	if err := http.ListenAndServe(":8080", nil); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
