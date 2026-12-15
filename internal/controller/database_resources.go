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
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"

	databasesv1alpha1 "github.com/jahnavigajjala-3/database-operator/api/v1alpha1"
)

const (
	defaultStorageSize = "1Gi"
	labelAppName       = "app.kubernetes.io/name"
	labelAppManagedBy  = "app.kubernetes.io/managed-by"
	labelDatabase      = "database"
	valAppName         = "database-operator"
	valAppManagedBy    = "database-controller"
)

// getEngineConfig returns port, mount path, and env var name for postgres or mysql
func getEngineConfig(engine string) (int32, string, string) {
	switch strings.ToLower(engine) {
	case "mysql":
		return 3306, "/var/lib/mysql", "MYSQL_ROOT_PASSWORD"
	case "postgres":
		fallthrough
	default:
		return 5432, "/var/lib/postgresql/data", "POSTGRES_PASSWORD"
	}
}

// generatePassword returns a random URL-safe password
func generatePassword() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// buildSecret constructs the credentials Secret for the database
func buildSecret(db *databasesv1alpha1.Database, scheme *runtime.Scheme) (*corev1.Secret, error) {
	secretName := fmt.Sprintf("%s-credentials", db.Name)
	labels := map[string]string{
		labelAppName:      valAppName,
		labelAppManagedBy: valAppManagedBy,
		labelDatabase:     db.Name,
	}

	password, err := generatePassword()
	if err != nil {
		return nil, fmt.Errorf("generating password: %w", err)
	}

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      secretName,
			Namespace: db.Namespace,
			Labels:    labels,
		},
		Type: corev1.SecretTypeOpaque,
		StringData: map[string]string{
			"username": "root",
			"password": password,
		},
	}

	if err := ctrl.SetControllerReference(db, secret, scheme); err != nil {
		return nil, err
	}
	return secret, nil
}

// buildStatefulSet constructs the StatefulSet for the database
func buildStatefulSet(db *databasesv1alpha1.Database, scheme *runtime.Scheme) (*appsv1.StatefulSet, error) {
	replicas := int32(1)
	image := fmt.Sprintf("%s:%s", db.Spec.Engine, db.Spec.Version)
	port, mountPath, envVarName := getEngineConfig(db.Spec.Engine)
	secretName := fmt.Sprintf("%s-credentials", db.Name)

	storageSizeStr := db.Spec.StorageSize
	if storageSizeStr == "" {
		storageSizeStr = defaultStorageSize
	}
	storageQuantity, err := resource.ParseQuantity(storageSizeStr)
	if err != nil {
		storageQuantity = resource.MustParse(defaultStorageSize)
	}

	labels := map[string]string{
		labelAppName:      valAppName,
		labelAppManagedBy: valAppManagedBy,
		labelDatabase:     db.Name,
	}

	env := []corev1.EnvVar{
		{
			Name: envVarName,
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: secretName},
					Key:                  "password",
				},
			},
		},
	}
	if strings.ToLower(db.Spec.Engine) == "postgres" {
		// Use a subdirectory so lost+found on the volume root does not break initdb
		env = append(env, corev1.EnvVar{Name: "PGDATA", Value: mountPath + "/pgdata"})
	}

	sts := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      db.Name,
			Namespace: db.Namespace,
			Labels:    labels,
		},
		Spec: appsv1.StatefulSetSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{
				MatchLabels: map[string]string{labelDatabase: db.Name},
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{labelDatabase: db.Name},
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Name:  db.Spec.Engine,
							Image: image,
							Ports: []corev1.ContainerPort{
								{
									Name:          db.Spec.Engine,
									ContainerPort: port,
								},
							},
							Env: env,
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceCPU:    resource.MustParse("100m"),
									corev1.ResourceMemory: resource.MustParse("256Mi"),
								},
								Limits: corev1.ResourceList{
									corev1.ResourceMemory: resource.MustParse("1Gi"),
								},
							},
							ReadinessProbe: &corev1.Probe{
								ProbeHandler: corev1.ProbeHandler{
									TCPSocket: &corev1.TCPSocketAction{Port: intstr.FromInt32(port)},
								},
								InitialDelaySeconds: 10,
								PeriodSeconds:       10,
							},
							LivenessProbe: &corev1.Probe{
								ProbeHandler: corev1.ProbeHandler{
									TCPSocket: &corev1.TCPSocketAction{Port: intstr.FromInt32(port)},
								},
								InitialDelaySeconds: 30,
								PeriodSeconds:       20,
							},
							VolumeMounts: []corev1.VolumeMount{
								{
									Name:      "data",
									MountPath: mountPath,
								},
							},
						},
					},
				},
			},
			VolumeClaimTemplates: []corev1.PersistentVolumeClaim{
				{
					ObjectMeta: metav1.ObjectMeta{
						Name: "data",
					},
					Spec: corev1.PersistentVolumeClaimSpec{
						AccessModes: []corev1.PersistentVolumeAccessMode{
							corev1.ReadWriteOnce,
						},
						Resources: corev1.VolumeResourceRequirements{
							Requests: corev1.ResourceList{
								corev1.ResourceStorage: storageQuantity,
							},
						},
					},
				},
			},
		},
	}

	if err := ctrl.SetControllerReference(db, sts, scheme); err != nil {
		return nil, err
	}
	return sts, nil
}

// buildService constructs the ClusterIP Service for the database
func buildService(db *databasesv1alpha1.Database, scheme *runtime.Scheme) (*corev1.Service, error) {
	port, _, _ := getEngineConfig(db.Spec.Engine)
	labels := map[string]string{
		labelAppName:      valAppName,
		labelAppManagedBy: valAppManagedBy,
		labelDatabase:     db.Name,
	}

	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      db.Name,
			Namespace: db.Namespace,
			Labels:    labels,
		},
		Spec: corev1.ServiceSpec{
			Type: corev1.ServiceTypeClusterIP,
			Selector: map[string]string{
				labelDatabase: db.Name,
			},
			Ports: []corev1.ServicePort{
				{
					Name:       db.Spec.Engine,
					Port:       port,
					TargetPort: intstr.FromInt32(port),
				},
			},
		},
	}

	if err := ctrl.SetControllerReference(db, svc, scheme); err != nil {
		return nil, err
	}
	return svc, nil
}
