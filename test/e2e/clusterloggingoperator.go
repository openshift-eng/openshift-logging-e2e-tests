package logging

import (
	"path/filepath"
	"strings"

	g "github.com/onsi/ginkgo/v2"
	exutil "github.com/openshift/origin/test/extended/util"

	project "github.com/openshift/openshift-logging-e2e-tests/internal/types/core/namespace"
	"github.com/openshift/openshift-logging-e2e-tests/internal/types/observability"
	"github.com/openshift/openshift-logging-e2e-tests/internal/types/operators/clusterserviceversion"
	"github.com/openshift/openshift-logging-e2e-tests/internal/types/operators/subscription"
	"github.com/openshift/openshift-logging-e2e-tests/test/e2e/testdata"
)

const (
	basePath         = "logging"
	pathSubscription = "subscription"
)

type DeployOption func(so *SubscriptionObjects)

func OptionSkipCaseWhenFailed(so *SubscriptionObjects) {
	so.SkipCaseWhenFailed = true
}

func DeployClusterLoggingOperator(oc *exutil.CLI, options ...DeployOption) *SubscriptionObjects {
	loggingBaseDir := testdata.FixturePath(basePath)
	so := &SubscriptionObjects{
		OperatorName:  observability.OperatorName,
		Namespace:     observability.NamespaceClusterLoggingOperator,
		PackageName:   observability.PackageClusterLogging,
		Subscription:  filepath.Join(loggingBaseDir, pathSubscription, "sub-template.yaml"),
		OperatorGroup: filepath.Join(loggingBaseDir, pathSubscription, "allnamespace-og.yaml"),
	}
	for _, o := range options {
		o(so)
	}
	g.By("deploy cluster-logging-operator")
	so.SubscribeOperator(oc)
	return so
}

func DeployLokiOperator(oc *exutil.CLI, options ...DeployOption) *SubscriptionObjects {
	loggingBaseDir := testdata.FixturePath(basePath)
	so := &SubscriptionObjects{
		OperatorName:  "loki-operator-controller-manager",
		Namespace:     loNS,
		PackageName:   "loki-operator",
		Subscription:  filepath.Join(loggingBaseDir, pathSubscription, "sub-template.yaml"),
		OperatorGroup: filepath.Join(loggingBaseDir, pathSubscription, "allnamespace-og.yaml"),
	}
	for _, o := range options {
		o(so)
	}
	g.By("deploy loki-operator")
	so.SubscribeOperator(oc)
	return so
}

func UninstallOperator(oc *exutil.CLI, namespace, packageName string) {
	_ = subscription.Delete(oc, namespace, packageName)
	_ = clusterserviceversion.Delete(oc, namespace, packageName)
	// do not remove namespace openshift-logging and openshift-operators-redhat, and preserve the operatorgroup as there
	// may have several operators deployed in one namespace
	// for example: loki-operator
	if namespace != observability.NamespaceClusterLoggingOperator && namespace != observability.NamespaceLokiOperator && !strings.HasPrefix(namespace, "e2e-test-") {
		project.Delete(oc, namespace)
	}
}
