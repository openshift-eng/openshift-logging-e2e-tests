package observability

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/openshift/openshift-logging-e2e-tests/internal/lib/random"
	"github.com/openshift/openshift-logging-e2e-tests/test/e2e/testdata"
	exutil "github.com/openshift/origin/test/extended/util"
	"github.com/openshift/origin/test/extended/util/compat_otp"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	e2e "k8s.io/kubernetes/test/e2e/framework"

	"github.com/openshift/openshift-logging-e2e-tests/internal/lib/metrics"
	"github.com/openshift/openshift-logging-e2e-tests/internal/suite/helpers"
	"github.com/openshift/openshift-logging-e2e-tests/internal/types"
	"github.com/openshift/openshift-logging-e2e-tests/internal/types/apps/daemonset"
	"github.com/openshift/openshift-logging-e2e-tests/internal/types/core/serviceaccount"
	"github.com/openshift/openshift-logging-e2e-tests/internal/types/openshift"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type ClusterLogForwarder struct {
	CollectApplicationLogs    bool // optional, if true, will add cluster-role/collect-application-logs to the serviceAccount
	CollectAuditLogs          bool // optional, if true, will add cluster-role/collect-audit-logs to the serviceAccount
	CollectInfrastructureLogs bool // optional, if true, will add cluster-role/collect-infrastructure-logs to the serviceAccount
	EnableMonitoring          bool // optional, if true, will add label `openshift.io/cluster-monitoring: "true"` to the project, and create role/prometheus-k8s rolebinding/prometheus-k8s in the namespace, works when when !(clf.namespace == "openshift-operators-redhat" || clf.namespace == "openshift-logging")
	ServiceAccountName        string
	TemplateFile              string // the template used to create clusterlogforwarder, no default value
	SecretName                string // optional, if it's specified, when creating CLF, the parameter `"SECRET_NAME="+clf.secretName` will be added automatically
	WaitForPodReady           bool   // optional, if true, will check daemonset stats
	Oc                        *exutil.CLI
	templateParameters        []string
	types.Resource
}

func NewClusterLogForwarder(oc *exutil.CLI, name, namespace string, inits ...func(*ClusterLogForwarder)) *ClusterLogForwarder {
	clf := &ClusterLogForwarder{
		Oc:                 oc,
		Resource:           *types.NewResource(ApiGroupClusterLogForwarder, name, namespace),
		ServiceAccountName: random.StringWithPrefix("clf-"),
		WaitForPodReady:    true,
		templateParameters: []string{},
	}
	for _, f := range inits {
		f(clf)
	}
	return clf
}

func (clf *ClusterLogForwarder) CollectFromAuditLogs() *ClusterLogForwarder {
	clf.CollectAuditLogs = true
	return clf
}

func (clf *ClusterLogForwarder) CollectFromInfrastructureLogs() *ClusterLogForwarder {
	clf.CollectInfrastructureLogs = true
	return clf
}

func (clf *ClusterLogForwarder) CollectFromApplicationLogs() *ClusterLogForwarder {
	clf.CollectApplicationLogs = true
	return clf
}

func (clf *ClusterLogForwarder) ToSplunk(variant string, parameters ...TemplateParameter) *ClusterLogForwarder {
	clf.TemplateFile = filepath.Join(testdata.PathLogging(), "observability.openshift.io_clusterlogforwarder", variant)
	for _, p := range parameters {
		clf.templateParameters = append(clf.templateParameters, p.String())
	}
	return clf
}

// Create ClusterLogForwarder CR from a template
func (clf *ClusterLogForwarder) Create(optionalParameters ...string) {
	By(fmt.Sprintf("creating a ClusterLogForwarder with parameters: %v", optionalParameters))
	oc := clf.Oc
	//parameters := []string{"-f", clf.templateFile, "--ignore-unknown-parameters=true", "-p", "NAME=" + clf.name, "NAMESPACE=" + clf.namespace}
	if clf.Namespace != NamespaceClusterLoggingOperator {
		Expect(compat_otp.SetNamespacePrivileged(oc, clf.Namespace)).To(Succeed())
	}

	if clf.Namespace != NamespaceClusterLoggingOperator && clf.Namespace != NamespaceLokiOperator && clf.EnableMonitoring {
		metrics.EnableClusterMonitoring(oc, clf.Namespace)
	}

	parameters := []string{"-n", clf.Namespace, "-f", clf.TemplateFile, "-p", "NAME=" + clf.Name, "NAMESPACE=" + clf.Namespace}
	if clf.SecretName != "" {
		parameters = append(parameters, "SECRET_NAME="+clf.SecretName)
	}

	if clf.ServiceAccountName != "" {
		clf.CreateServiceAccount()
		parameters = append(parameters, "SERVICE_ACCOUNT_NAME="+clf.ServiceAccountName)
	}

	if len(optionalParameters) > 0 {
		parameters = append(parameters, optionalParameters...)
	}

	if len(clf.templateParameters) > 0 {
		parameters = append(parameters, clf.templateParameters...)
	}

	file, processErr := openshift.ProcessTemplate(oc, parameters...)
	defer os.Remove(file)
	if processErr != nil {
		e2e.Failf("error processing file: %v", processErr)
	}
	err := oc.AsAdmin().WithoutNamespace().Run("create").Args("-f", file, "-n", clf.Namespace).Execute()
	if err != nil {
		e2e.Failf("error creating clusterlogforwarder: %v", err)
	}
	clf.WaitForResourceToAppear(clf.Oc)
	if clf.WaitForPodReady {
		clf.WaitForCollectorPodsReady()
	}
}

func (clf *ClusterLogForwarder) WaitForCollectorPodsReady() {
	daemonset.WaitForPodsToBeReady(clf.Oc, clf.Namespace, clf.Name)
}

// Update existing ClusterLogForwarder CR.
// If template is specified, then run command `oc process -f template -p patches | oc apply -f -`;
// otherwise run command `oc patch clusterlogforwarder/${clf.Name} -p patches`.
// When patching, add `--type=` at the end of patches.
func (clf *ClusterLogForwarder) Update(template string, patches ...string) {
	oc := clf.Oc
	var err error
	if template != "" {
		parameters := []string{"-n", clf.Namespace, "-f", template, "-p", "NAME=" + clf.Name, "NAMESPACE=" + clf.Namespace}
		if clf.SecretName != "" {
			parameters = append(parameters, "SECRET_NAME="+clf.SecretName)
		}
		parameters = append(parameters, "SERVICE_ACCOUNT_NAME="+clf.ServiceAccountName)

		if len(patches) > 0 {
			parameters = append(parameters, patches...)
		}
		file, processErr := openshift.ProcessTemplate(oc, parameters...)
		defer os.Remove(file)
		if processErr != nil {
			e2e.Failf("error processing file: %v", processErr)
		}
		err = oc.AsAdmin().WithoutNamespace().Run("apply").Args("-f", file, "-n", clf.Namespace).Execute()
	} else {
		parameters := []string{"clusterlogforwarders.observability.openshift.io/" + clf.Name, "-n", clf.Namespace, "-p"}
		parameters = append(parameters, patches...)
		err = oc.AsAdmin().WithoutNamespace().Run("patch").Args(parameters...).Execute()
	}
	if err != nil {
		e2e.Failf("error updating clusterlogforwarder: %v", err)
	}
}

// Patch existing ClusterLogForwarder CR and return the output
func (clf *ClusterLogForwarder) Patch(patchString string) (string, error) {
	parameters := []string{"clusterlogforwarders.observability.openshift.io/" + clf.Name, "-n", clf.Namespace, "-p"}
	parameters = append(parameters, patchString, "--type=json")
	return clf.Oc.AsAdmin().WithoutNamespace().Run("patch").Args(parameters...).Output()
}

// CreateServiceAccount creates the serviceaccount and add the required clusterroles to the serviceaccount
func (clf *ClusterLogForwarder) CreateServiceAccount() {
	oc := clf.Oc
	_, err := oc.AdminKubeClient().CoreV1().ServiceAccounts(clf.Namespace).Get(context.Background(), clf.ServiceAccountName, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		err = serviceaccount.Create(clf.Oc, clf.Namespace, clf.ServiceAccountName)
		if err != nil {
			e2e.Failf("can't create the serviceaccount: %v", err)
		}
	}
	if clf.CollectApplicationLogs {
		err = serviceaccount.AddClusterRole(oc, clf.Namespace, clf.ServiceAccountName, ClusterRoleCollectApplicationLogs)
		Expect(err).NotTo(HaveOccurred())
	}
	if clf.CollectInfrastructureLogs {
		err = serviceaccount.AddClusterRole(oc, clf.Namespace, clf.ServiceAccountName, ClusterRoleCollectInfrastructureLogs)
		Expect(err).NotTo(HaveOccurred())
	}
	if clf.CollectAuditLogs {
		err = serviceaccount.AddClusterRole(oc, clf.Namespace, clf.ServiceAccountName, ClusterRoleCollectAuditLogs)
		Expect(err).NotTo(HaveOccurred())
	}
}

// Delete the ClusterLogForwarder CR
func (clf *ClusterLogForwarder) Delete() {
	err := clf.Clear(clf.Oc)
	compat_otp.AssertWaitPollNoErr(err, fmt.Sprintf("clusterlogforwarder/%s in project/%s is not deleted", clf.Name, clf.Namespace))
	if clf.ServiceAccountName != "" {
		if clf.CollectApplicationLogs {
			helpers.LogOnError(serviceaccount.RemoveClusterRole(clf.Oc, clf.Namespace, clf.ServiceAccountName, ClusterRoleCollectApplicationLogs))
		}
		if clf.CollectInfrastructureLogs {
			helpers.LogOnError(serviceaccount.RemoveClusterRole(clf.Oc, clf.Namespace, clf.ServiceAccountName, ClusterRoleCollectInfrastructureLogs))
		}
		if clf.CollectAuditLogs {
			helpers.LogOnError(serviceaccount.RemoveClusterRole(clf.Oc, clf.Namespace, clf.ServiceAccountName, ClusterRoleCollectAuditLogs))
		}
		helpers.LogOnError(types.NewResource(serviceaccount.Kind, clf.ServiceAccountName, clf.Namespace).Clear(clf.Oc))
	}

	err = types.NewResource(daemonset.Kind, clf.Name, clf.Namespace).WaitUntilResourceIsGone(clf.Oc)
	compat_otp.AssertWaitPollNoErr(err, fmt.Sprintf("daemonset/%s in project/%s is not deleted", clf.Name, clf.Namespace))
}
