package controller

import (
	"context"
	"fmt"
	"time"

	scalerv1 "github.com/nirmid/scaler-operator/api/v1"
	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
)

// ScalingRuleReconciler reconciles a ScalingRule object
type ScalingRuleReconciler struct {
	client.Client
	Scheme  *runtime.Scheme
	Fetcher QueueLengthFetcher
}

func retry(attempts int, sleep time.Duration, fn func() error) error {
	var lastErr error
	for i := 0; i < attempts; i++ {
		err := fn()
		if err == nil {
			return nil // Success
		}
		lastErr = err
		if i < attempts-1 {
			time.Sleep(sleep)
			sleep *= 2
		}
	}
	return fmt.Errorf("after %d attempts, last error: %w", attempts, lastErr)
}

// Reconcile +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=scaler.mycompany.com,resources=scalingrules,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=scaler.mycompany.com,resources=scalingrules/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=scaler.mycompany.com,resources=scalingrules/finalizers,verbs=update
func (r *ScalingRuleReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	var rule scalerv1.ScalingRule
	if err := r.Get(ctx, req.NamespacedName, &rule); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	requeueDuration := time.Duration(rule.Spec.PollIntervalSeconds) * time.Second

	var deploy appsv1.Deployment
	if err := r.Get(ctx, types.NamespacedName{Name: rule.Spec.DeploymentName, Namespace: rule.Spec.Namespace}, &deploy); err != nil {
		if errors.IsNotFound(err) {
			log.Error(err, "Target deployment not found", "deployment", rule.Spec.DeploymentName)
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	rule.Status.CurrentReplicas = deploy.Status.Replicas

	var queueLength int32
	var fetchErr error

	err := retry(3, 500*time.Millisecond, func() error {
		queueLength, fetchErr = r.Fetcher.Fetch(rule.Spec.NatsMonitoringURL, rule.Spec.Subject)
		return fetchErr
	})
	if err != nil {
		log.Error(err, "failed to fetch queue length from NATS")
	}

	isStable := deploy.Status.ObservedGeneration >= deploy.Generation && deploy.Status.AvailableReplicas == *deploy.Spec.Replicas

	if !isStable {
		log.Info("Deployment is not stable, pausing scaling evaluation",
			"deployment", deploy.Name,
			"reason", "status has not converged with spec",
			"specReplicas", *deploy.Spec.Replicas,
			"availableReplicas", deploy.Status.AvailableReplicas)

		return ctrl.Result{RequeueAfter: requeueDuration}, nil
	}

	if rule.Status.LastScaleTime != nil {
		cooldownDuration := time.Duration(rule.Spec.CooldownSeconds) * time.Second
		if time.Since(rule.Status.LastScaleTime.Time) < cooldownDuration {
			log.Info("In cooldown period, skipping scaling evaluation", "Deployment", deploy.Name)
			if statusUpdateErr := r.Status().Update(ctx, &rule); statusUpdateErr != nil {
				log.Error(statusUpdateErr, "failed to update ScalingRule status during cooldown")
			}
			return ctrl.Result{RequeueAfter: time.Duration(rule.Spec.PollIntervalSeconds) * time.Second}, nil
		}
	}

	currentReplicas := *deploy.Spec.Replicas
	shouldScaleUp := rule.Spec.ScaleUpThreshold < queueLength && currentReplicas < rule.Spec.MaxReplicas
	shouldScaleDown := rule.Spec.ScaleDownThreshold > queueLength && currentReplicas > rule.Spec.MinReplicas

	var desiredReplicas = currentReplicas
	if shouldScaleUp {
		desiredReplicas = currentReplicas + 1
	} else if shouldScaleDown {
		desiredReplicas = currentReplicas - 1
	}

	if desiredReplicas == currentReplicas {
		log.V(1).Info("No scaling action needed.")
	} else {
		reason := ""
		if shouldScaleUp {
			reason = fmt.Sprintf("Scale-up triggered: queue length (%d) is above threshold (%d)", queueLength, rule.Spec.ScaleUpThreshold)
		} else { // shouldScaleDown
			reason = fmt.Sprintf("Scale-down triggered: queue length (%d) is below threshold (%d)", queueLength, rule.Spec.ScaleDownThreshold)
		}

		log.Info("Scaling deployment",
			"deployment", deploy.Name,
			"from", currentReplicas,
			"to", desiredReplicas,
			"reason", reason)

		event := scalerv1.ScaleEvent{
			Time:         metav1.Now(),
			FromReplicas: currentReplicas,
			ToReplicas:   desiredReplicas,
			Reason:       reason,
		}
		rule.Status.History = append([]scalerv1.ScaleEvent{event}, rule.Status.History...)

		historyLimit := rule.Spec.HistoryLimit
		if historyLimit <= 0 {
			historyLimit = 10
		}
		if len(rule.Status.History) > historyLimit {
			rule.Status.History = rule.Status.History[:historyLimit]
		}

		*deploy.Spec.Replicas = desiredReplicas
		if err := r.Update(ctx, &deploy); err != nil {
			log.Error(err, "Failed to update deployment replica count")
			return ctrl.Result{}, err
		}
		rule.Status.LastScaleTime = &event.Time
	}

	if err := r.Status().Update(ctx, &rule); err != nil {
		log.Error(err, "failed to update ScalingRule status")
		return ctrl.Result{}, err
	}

	return ctrl.Result{RequeueAfter: requeueDuration}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *ScalingRuleReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&scalerv1.ScalingRule{}).
		Owns(&appsv1.Deployment{}).
		Named("scalingrule").
		Complete(r)
}
