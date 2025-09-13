package controller

import (
	"context"
	"sync"
	"time"

	scalerv1 "github.com/nirmid/scaler-operator/api/v1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// MockFetcher remains unchanged
type MockFetcher struct {
	mutex        sync.Mutex
	QueueLengths []int32
	ShouldError  bool
}

func (m *MockFetcher) Fetch(monitoringURL, subject string) (int32, error) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if m.ShouldError {
		return 0, context.DeadlineExceeded
	}
	if len(m.QueueLengths) == 0 {
		return 0, nil
	}
	nextVal := m.QueueLengths[0]
	if len(m.QueueLengths) > 1 {
		m.QueueLengths = m.QueueLengths[1:]
	}
	return nextVal, nil
}

var _ = Describe("ScalingRule Controller", func() {
	const (
		ScalingRuleName      = "test-scalingrule"
		ScalingRuleNamespace = "default"
		DeploymentName       = "test-deployment"
		timeout              = time.Second * 10
		interval             = time.Millisecond * 250
	)

	var (
		deployment  *appsv1.Deployment
		scalingRule *scalerv1.ScalingRule
	)
	
	setDeploymentStatus := func(key types.NamespacedName, replicas int32, generation int64) {
		Eventually(func(g Gomega) {
			d := &appsv1.Deployment{}
			g.Expect(k8sClient.Get(context.Background(), key, d)).To(Succeed())

			d.Status.Replicas = replicas
			d.Status.ReadyReplicas = replicas
			d.Status.AvailableReplicas = replicas
			d.Status.UpdatedReplicas = replicas
			d.Status.ObservedGeneration = generation

			g.Expect(k8sClient.Status().Update(context.Background(), d)).To(Succeed())
		}, timeout, interval).Should(Succeed())
	}

	BeforeEach(func() {
		mockFetcher.mutex.Lock()
		mockFetcher.QueueLengths = nil
		mockFetcher.ShouldError = false
		mockFetcher.mutex.Unlock()

		deployment = &appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{Name: DeploymentName, Namespace: ScalingRuleNamespace},
			Spec: appsv1.DeploymentSpec{
				Replicas: func() *int32 { r := int32(1); return &r }(),
				Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "test"}},
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "test"}},
					Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "main", Image: "nginx"}}},
				},
			},
		}

		scalingRule = &scalerv1.ScalingRule{
			ObjectMeta: metav1.ObjectMeta{Name: ScalingRuleName, Namespace: ScalingRuleNamespace},
			Spec: scalerv1.ScalingRuleSpec{
				DeploymentName:      DeploymentName,
				Namespace:           ScalingRuleNamespace,
				MinReplicas:         1,
				MaxReplicas:         3,
				ScaleUpThreshold:    50,
				ScaleDownThreshold:  10,
				PollIntervalSeconds: 1,
				CooldownSeconds:     2,
			},
		}
	})

	AfterEach(func() {
		By("deleting the test resources")
		_ = k8sClient.Delete(context.Background(), scalingRule)
		_ = k8sClient.Delete(context.Background(), deployment)

		By("waiting for test resources to be fully deleted")
		Eventually(func() bool {
			err := k8sClient.Get(context.Background(), types.NamespacedName{Name: scalingRule.Name, Namespace: scalingRule.Namespace}, &scalerv1.ScalingRule{})
			return errors.IsNotFound(err)
		}, timeout, interval).Should(BeTrue())

		Eventually(func() bool {
			err := k8sClient.Get(context.Background(), types.NamespacedName{Name: deployment.Name, Namespace: deployment.Namespace}, &appsv1.Deployment{})
			return errors.IsNotFound(err)
		}, timeout, interval).Should(BeTrue())
	})

	Context("When scaling up", func() {
		It("Should scale the deployment from 1 to 2 replicas", func() {
			Expect(k8sClient.Create(context.Background(), deployment)).Should(Succeed())
			deploymentLookupKey := types.NamespacedName{Name: DeploymentName, Namespace: ScalingRuleNamespace}
			setDeploymentStatus(deploymentLookupKey, 1, 1) // On create, generation is 1
			Expect(k8sClient.Create(context.Background(), scalingRule)).Should(Succeed())

			mockFetcher.QueueLengths = []int32{100}

			Eventually(func() (int32, error) {
				d := &appsv1.Deployment{}
				if err := k8sClient.Get(context.Background(), deploymentLookupKey, d); err != nil {
					return 0, err
				}
				return *d.Spec.Replicas, nil
			}, timeout, interval).Should(Equal(int32(2)))
		})
	})

	Context("When scaling down", func() {
		It("Should scale the deployment from 3 to 2 replicas", func() {
			*deployment.Spec.Replicas = 3
			Expect(k8sClient.Create(context.Background(), deployment)).Should(Succeed())
			deploymentLookupKey := types.NamespacedName{Name: DeploymentName, Namespace: ScalingRuleNamespace}
			setDeploymentStatus(deploymentLookupKey, 3, 1) // On create, generation is 1
			Expect(k8sClient.Create(context.Background(), scalingRule)).Should(Succeed())

			mockFetcher.QueueLengths = []int32{5}

			Eventually(func() (int32, error) {
				d := &appsv1.Deployment{}
				if err := k8sClient.Get(context.Background(), deploymentLookupKey, d); err != nil {
					return 0, err
				}
				return *d.Spec.Replicas, nil
			}, timeout, interval).Should(Equal(int32(2)))
		})
	})

	Context("When respecting the cooldown period", func() {
		It("Should wait for the cooldown period before scaling again", func() {
			scalingRule.Spec.CooldownSeconds = 5
			scalingRule.Spec.MaxReplicas = 5
			Expect(k8sClient.Create(context.Background(), deployment)).Should(Succeed())
			deploymentLookupKey := types.NamespacedName{Name: DeploymentName, Namespace: ScalingRuleNamespace}
			setDeploymentStatus(deploymentLookupKey, 1, 1)
			Expect(k8sClient.Create(context.Background(), scalingRule)).Should(Succeed())

			mockFetcher.QueueLengths = []int32{100}

			By("Waiting for the first scale-up (1 -> 2)")
			Eventually(func(g Gomega) {
				d := &appsv1.Deployment{}
				g.Expect(k8sClient.Get(context.Background(), deploymentLookupKey, d)).To(Succeed())
				g.Expect(*d.Spec.Replicas).To(Equal(int32(2)))
			}, timeout, interval).Should(Succeed())

			By("Simulating the second replica becoming available")
			d := &appsv1.Deployment{}
			Expect(k8sClient.Get(context.Background(), deploymentLookupKey, d)).To(Succeed())
			setDeploymentStatus(deploymentLookupKey, 2, d.Generation) // Use the latest generation

			By("Consistently checking that no scaling happens during cooldown")
			Consistently(func() (int32, error) {
				d := &appsv1.Deployment{}
				if err := k8sClient.Get(context.Background(), deploymentLookupKey, d); err != nil {
					return 0, err
				}
				return *d.Spec.Replicas, nil
			}, time.Second*3, interval).Should(Equal(int32(2)))

			By("Eventually checking for the second scale-up after cooldown (2 -> 3)")
			Eventually(func() (int32, error) {
				d := &appsv1.Deployment{}
				if err := k8sClient.Get(context.Background(), deploymentLookupKey, d); err != nil {
					return 0, err
				}
				return *d.Spec.Replicas, nil
			}, timeout*2, interval).Should(Equal(int32(3)))
		})
	})

	Context("When the target deployment is unhealthy", func() {
		It("Should pause scale-up operations until the deployment is stable", func() {
			Expect(k8sClient.Create(context.Background(), deployment)).Should(Succeed())
			deploymentLookupKey := types.NamespacedName{Name: DeploymentName, Namespace: ScalingRuleNamespace}
			setDeploymentStatus(deploymentLookupKey, 1, 1)
			Expect(k8sClient.Create(context.Background(), scalingRule)).Should(Succeed())

			By("triggering a scale-up with a high queue length")
			mockFetcher.QueueLengths = []int32{100}

			By("waiting for the controller to update the deployment spec to 2")
			Eventually(func() (int32, error) {
				d := &appsv1.Deployment{}
				if err := k8sClient.Get(context.Background(), deploymentLookupKey, d); err != nil {
					return 0, err
				}
				return *d.Spec.Replicas, nil
			}, timeout, interval).Should(Equal(int32(2)))

			By("ensuring the controller does not scale further while status is unconverged")
			Consistently(func() (int32, error) {
				d := &appsv1.Deployment{}
				if err := k8sClient.Get(context.Background(), deploymentLookupKey, d); err != nil {
					return 0, err
				}
				return *d.Spec.Replicas, nil
			}, time.Second*5, interval).Should(Equal(int32(2)), "The controller should not scale up from 2 to 3")

			By("making the deployment healthy again by updating its status")
			d := &appsv1.Deployment{}
			Expect(k8sClient.Get(context.Background(), deploymentLookupKey, d)).To(Succeed())
			setDeploymentStatus(deploymentLookupKey, 2, d.Generation) // Use latest generation

			By("verifying the controller resumes scaling now that the deployment is healthy")
			Eventually(func() (int32, error) {
				d := &appsv1.Deployment{}
				if err := k8sClient.Get(context.Background(), deploymentLookupKey, d); err != nil {
					return 0, err
				}
				return *d.Spec.Replicas, nil
			}, timeout, interval).Should(Equal(int32(3)))
		})
	})
})
