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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	databasesv1alpha1 "github.com/jahnavigajjala-3/database-operator/api/v1alpha1"
)

var _ = Describe("Database Controller", func() {
	Context("When reconciling a Postgres Database resource", func() {
		const (
			resourceName      = "test-postgres-db"
			resourceNamespace = "default"
		)

		ctx := context.Background()
		typeNamespacedName := types.NamespacedName{
			Name:      resourceName,
			Namespace: resourceNamespace,
		}

		BeforeEach(func() {
			By("creating the custom resource for Postgres Database")
			db := &databasesv1alpha1.Database{}
			err := k8sClient.Get(ctx, typeNamespacedName, db)
			if err != nil && errors.IsNotFound(err) {
				resource := &databasesv1alpha1.Database{
					ObjectMeta: metav1.ObjectMeta{
						Name:      resourceName,
						Namespace: resourceNamespace,
					},
					Spec: databasesv1alpha1.DatabaseSpec{
						Engine:      "postgres",
						Version:     "15",
						StorageSize: "2Gi",
					},
				}
				Expect(k8sClient.Create(ctx, resource)).To(Succeed())
			}
		})

		AfterEach(func() {
			resource := &databasesv1alpha1.Database{}
			err := k8sClient.Get(ctx, typeNamespacedName, resource)
			if err == nil {
				By("Cleanup Postgres Database instance")
				Expect(k8sClient.Delete(ctx, resource)).To(Succeed())
			}
		})

		It("should successfully reconcile Postgres resources (Secret, StatefulSet, Service, Status)", func() {
			controllerReconciler := &DatabaseReconciler{
				Client: k8sClient,
				Scheme: k8sClient.Scheme(),
			}

			By("Reconciling the Database resource")
			_, err := controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			Expect(err).NotTo(HaveOccurred())

			By("Verifying Secret creation")
			secret := &corev1.Secret{}
			secretKey := types.NamespacedName{Name: resourceName + "-credentials", Namespace: resourceNamespace}
			Expect(k8sClient.Get(ctx, secretKey, secret)).To(Succeed())
			Expect(secret.Data["username"]).To(Equal([]byte("root")))
			Expect(secret.Data["password"]).NotTo(BeEmpty())

			By("Verifying StatefulSet creation and specifications")
			sts := &appsv1.StatefulSet{}
			Expect(k8sClient.Get(ctx, typeNamespacedName, sts)).To(Succeed())
			Expect(sts.Spec.Template.Spec.Containers).To(HaveLen(1))
			Expect(sts.Spec.Template.Spec.Containers[0].Image).To(Equal("postgres:15"))
			Expect(sts.Spec.Template.Spec.Containers[0].Ports[0].ContainerPort).To(Equal(int32(5432)))
			Expect(sts.Spec.Template.Spec.Containers[0].VolumeMounts[0].MountPath).To(Equal("/var/lib/postgresql/data"))
			Expect(sts.Spec.VolumeClaimTemplates[0].Spec.Resources.Requests[corev1.ResourceStorage]).To(Equal(resource.MustParse("2Gi")))

			By("Verifying Service creation")
			svc := &corev1.Service{}
			Expect(k8sClient.Get(ctx, typeNamespacedName, svc)).To(Succeed())
			Expect(svc.Spec.Ports[0].Port).To(Equal(int32(5432)))
			Expect(svc.Spec.Selector["database"]).To(Equal(resourceName))

			By("Verifying Database Status condition")
			db := &databasesv1alpha1.Database{}
			Expect(k8sClient.Get(ctx, typeNamespacedName, db)).To(Succeed())
			readyCond := meta.FindStatusCondition(db.Status.Conditions, ConditionTypeReady)
			Expect(readyCond).NotTo(BeNil())
		})
	})

	Context("When reconciling a MySQL Database resource", func() {
		const (
			resourceName      = "test-mysql-db"
			resourceNamespace = "default"
		)

		ctx := context.Background()
		typeNamespacedName := types.NamespacedName{
			Name:      resourceName,
			Namespace: resourceNamespace,
		}

		BeforeEach(func() {
			By("creating the custom resource for MySQL Database")
			db := &databasesv1alpha1.Database{}
			err := k8sClient.Get(ctx, typeNamespacedName, db)
			if err != nil && errors.IsNotFound(err) {
				resource := &databasesv1alpha1.Database{
					ObjectMeta: metav1.ObjectMeta{
						Name:      resourceName,
						Namespace: resourceNamespace,
					},
					Spec: databasesv1alpha1.DatabaseSpec{
						Engine:      "mysql",
						Version:     "8.0",
						StorageSize: "5Gi",
					},
				}
				Expect(k8sClient.Create(ctx, resource)).To(Succeed())
			}
		})

		AfterEach(func() {
			resource := &databasesv1alpha1.Database{}
			err := k8sClient.Get(ctx, typeNamespacedName, resource)
			if err == nil {
				By("Cleanup MySQL Database instance")
				Expect(k8sClient.Delete(ctx, resource)).To(Succeed())
			}
		})

		It("should successfully reconcile MySQL resources with port 3306 and mount path", func() {
			controllerReconciler := &DatabaseReconciler{
				Client: k8sClient,
				Scheme: k8sClient.Scheme(),
			}

			_, err := controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			Expect(err).NotTo(HaveOccurred())

			By("Verifying MySQL StatefulSet container port and mount path")
			sts := &appsv1.StatefulSet{}
			Expect(k8sClient.Get(ctx, typeNamespacedName, sts)).To(Succeed())
			Expect(sts.Spec.Template.Spec.Containers[0].Image).To(Equal("mysql:8.0"))
			Expect(sts.Spec.Template.Spec.Containers[0].Ports[0].ContainerPort).To(Equal(int32(3306)))
			Expect(sts.Spec.Template.Spec.Containers[0].VolumeMounts[0].MountPath).To(Equal("/var/lib/mysql"))

			By("Verifying MySQL Service port")
			svc := &corev1.Service{}
			Expect(k8sClient.Get(ctx, typeNamespacedName, svc)).To(Succeed())
			Expect(svc.Spec.Ports[0].Port).To(Equal(int32(3306)))
		})
	})
})
