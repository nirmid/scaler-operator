package controller

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type JetStreamJSZ struct {
	Streams map[string]StreamInfo `json:"streams"`
}
type StreamInfo struct {
	State StreamState `json:"state"`
}
type StreamState struct {
	Msgs uint64 `json:"msgs"`
}

type QueueLengthFetcher interface {
	Fetch(monitoringURL, subject string) (int32, error)
}

type NatsFetcher struct {
	HTTPClient *http.Client
}

func (f *NatsFetcher) Fetch(monitoringURL, subject string) (int32, error) {
	resp, err := f.HTTPClient.Get(fmt.Sprintf("%s/jsz", monitoringURL))
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, err
	}

	var jsz JetStreamJSZ
	if err := json.Unmarshal(body, &jsz); err != nil {
		return 0, err
	}

	stream, ok := jsz.Streams[subject]
	if !ok {
		return 0, fmt.Errorf("subject %s not found in /jsz", subject)
	}

	return int32(stream.State.Msgs), nil
}
