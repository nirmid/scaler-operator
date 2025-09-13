package controller

import (
	"context"
	"encoding/json"
	"net/http"
	
	scalerv1 "github.com/nirmid/scaler-operator/api/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

type EventsServer struct {
	Client client.Client
}

type ScaleEventResponse struct {
	Name            string                `json:"name"`
	Namespace       string                `json:"namespace"`
	Deployment      string                `json:"deployment"`
	CurrentReplicas int32                 `json:"currentReplicas"`
	LastScaleTime   *metav1.Time          `json:"lastScaleTime,omitempty"`
	History         []scalerv1.ScaleEvent `json:"history,omitempty"`
}

func (s *EventsServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	logger := log.FromContext(r.Context())
	logger.Info("Handling request for /scaling-events")

	var rules scalerv1.ScalingRuleList
	if err := s.Client.List(context.Background(), &rules); err != nil {
		logger.Error(err, "failed to list ScalingRule resources")
		http.Error(w, "Failed to list resources", http.StatusInternalServerError)
		return
	}

	response := make([]ScaleEventResponse, 0, len(rules.Items))

	for _, rule := range rules.Items {
		response = append(response, ScaleEventResponse{
			Name:            rule.Name,
			Namespace:       rule.Namespace,
			Deployment:      rule.Spec.DeploymentName,
			CurrentReplicas: rule.Status.CurrentReplicas,
			LastScaleTime:   rule.Status.LastScaleTime,
			History:         rule.Status.History,
		})
	}

	jsonResponse, err := json.Marshal(response)
	if err != nil {
		logger.Error(err, "failed to marshal response to JSON")
		http.Error(w, "Failed to create JSON response", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(jsonResponse)
}
