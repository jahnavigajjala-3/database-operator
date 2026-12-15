/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"fmt"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	databasesv1alpha1 "github.com/jahnavigajjala-3/database-operator/api/v1alpha1"
)

// Condition types
const (
	ConditionTypeAvailable   = "Available"
	ConditionTypeProgressing = "Progressing"
	ConditionTypeDegraded    = "Degraded"
	ConditionTypeReady       = "Ready"
)

// DatabaseReconciler reconciles a Database object
type DatabaseReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=databases.jahnavi.dev,resources=databases,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=databases.jahnavi.dev,resources=databases/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=databases.jahnavi.dev,resources=databases/finalizers,verbs=update
// +kubebuilder:rbac:groups=apps,resources=statefulsets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=services,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=events.k8s.io,resources=events,verbs=create;patch

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
func (r *DatabaseReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	var db databasesv1alpha1.Database
	if err := r.Get(ctx, req.NamespacedName, &db); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		log.Error(err, "Failed to fetch Database")
		return ctrl.Result{}, err
	}

	log.Info("Reconciling Database", "name", db.Name, "engine", db.Spec.Engine, "version", db.Spec.Version)

	// 1. Reconcile Secret credentials
	secretName := fmt.Sprintf("%s-credentials", db.Name)
	var secret corev1.Secret
	err := r.Get(ctx, types.NamespacedName{Name: secretName, Namespace: db.Namespace}, &secret)
	if err != nil && apierrors.IsNotFound(err) {
		newSecret, err := buildSecret(&db, r.Scheme)
		if err != nil {
			log.Error(err, "Failed to build Secret", "name", secretName)
			return ctrl.Result{}, err
		}
		log.Info("Creating Secret", "name", secretName)
		if err := r.Create(ctx, newSecret); err != nil {
			log.Error(err, "Failed to create Secret", "name", secretName)
			return ctrl.Result{}, err
		}
	} else if err != nil {
		log.Error(err, "Failed to get Secret", "name", secretName)
		return ctrl.Result{}, err
	}

	// 2. Reconcile StatefulSet
	var sts appsv1.StatefulSet
	err = r.Get(ctx, types.NamespacedName{Name: db.Name, Namespace: db.Namespace}, &sts)
	if err != nil && apierrors.IsNotFound(err) {
		newSts, err := buildStatefulSet(&db, r.Scheme)
		if err != nil {
			log.Error(err, "Failed to build StatefulSet", "name", db.Name)
			return ctrl.Result{}, err
		}
		log.Info("Creating StatefulSet", "name", db.Name)
		if err := r.Create(ctx, newSts); err != nil {
			log.Error(err, "Failed to create StatefulSet", "name", db.Name)
			return ctrl.Result{}, err
		}
		sts = *newSts
	} else if err != nil {
		log.Error(err, "Failed to get StatefulSet", "name", db.Name)
		return ctrl.Result{}, err
	} else {
		// Update image if version or engine changed
		desiredImage := fmt.Sprintf("%s:%s", db.Spec.Engine, db.Spec.Version)
		if len(sts.Spec.Template.Spec.Containers) > 0 && sts.Spec.Template.Spec.Containers[0].Image != desiredImage {
			sts.Spec.Template.Spec.Containers[0].Image = desiredImage
			log.Info("Updating StatefulSet image", "name", db.Name, "image", desiredImage)
			if err := r.Update(ctx, &sts); err != nil {
				log.Error(err, "Failed to update StatefulSet", "name", db.Name)
				return ctrl.Result{}, err
			}
		}
	}

	// 3. Reconcile Service
	var svc corev1.Service
	err = r.Get(ctx, types.NamespacedName{Name: db.Name, Namespace: db.Namespace}, &svc)
	if err != nil && apierrors.IsNotFound(err) {
		newSvc, err := buildService(&db, r.Scheme)
		if err != nil {
			log.Error(err, "Failed to build Service", "name", db.Name)
			return ctrl.Result{}, err
		}
		log.Info("Creating Service", "name", db.Name)
		if err := r.Create(ctx, newSvc); err != nil {
			log.Error(err, "Failed to create Service", "name", db.Name)
			return ctrl.Result{}, err
		}
	} else if err != nil {
		log.Error(err, "Failed to get Service", "name", db.Name)
		return ctrl.Result{}, err
	}

	// 4. Update Status Conditions
	desiredReplicas := int32(1)
	if sts.Spec.Replicas != nil {
		desiredReplicas = *sts.Spec.Replicas
	}
	isReady := sts.Status.ReadyReplicas > 0 && sts.Status.ReadyReplicas == desiredReplicas
	statusBase := db.DeepCopy()
	var readyStatus = metav1.ConditionFalse
	var readyReason = "StatefulSetNotReady"
	var readyMessage = "Database StatefulSet replicas are not ready yet"

	if isReady {
		readyStatus = metav1.ConditionTrue
		readyReason = "StatefulSetReady"
		readyMessage = "Database StatefulSet is fully ready"
	}

	meta.SetStatusCondition(&db.Status.Conditions, metav1.Condition{
		Type:               ConditionTypeReady,
		Status:             readyStatus,
		Reason:             readyReason,
		Message:            readyMessage,
		LastTransitionTime: metav1.Now(),
	})

	meta.SetStatusCondition(&db.Status.Conditions, metav1.Condition{
		Type:               ConditionTypeAvailable,
		Status:             readyStatus,
		Reason:             readyReason,
		Message:            readyMessage,
		LastTransitionTime: metav1.Now(),
	})

	log.Info("Updating Database status", "name", db.Name, "ready", isReady)
	if err := r.Status().Patch(ctx, &db, client.MergeFrom(statusBase)); err != nil {
		log.Error(err, "Failed to update Database status", "name", db.Name)
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *DatabaseReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&databasesv1alpha1.Database{}).
		Owns(&appsv1.StatefulSet{}).
		Owns(&corev1.Service{}).
		Owns(&corev1.Secret{}).
		Named("database").
		Complete(r)
}
