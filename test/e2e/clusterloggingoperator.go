package logging

import (
	"path/filepath"
	"strings"

	g "github.com/onsi/ginkgo/v2"
	"github.com/openshift/openshift-logging-e2e-tests/internal/types"
	"github.com/openshift/openshift-logging-e2e-tests/internal/types/observability"
	"github.com/openshift/openshift-logging-e2e-tests/test/e2e/testdata"
	exutil "github.com/openshift/origin/test/extended/util"
)

const (
	basePath        = "logging"
	patSubscription = "subscription"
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
		Subscription:  filepath.Join(loggingBaseDir, patSubscription, "sub-template.yaml"),
		OperatorGroup: filepath.Join(loggingBaseDir, patSubscription, "allnamespace-og.yaml"),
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
		Subscription:  filepath.Join(loggingBaseDir, patSubscription, "sub-template.yaml"),
		OperatorGroup: filepath.Join(loggingBaseDir, patSubscription, "allnamespace-og.yaml"),
	}
	for _, o := range options {
		o(so)
	}
	g.By("deploy loki-operator")
	so.SubscribeOperator(oc)
	return so
}

func UninstallOperator(oc *exutil.CLI, namespace, packageName string) {
	//csv, _ := oc.AsAdmin().WithoutNamespace().Run("get").Args("-n", so.Namespace, "sub/"+so.PackageName, "-ojsonpath={.status.installedCSV}").Output()
	_ = types.NewResource("subscription", packageName, namespace).Clear(oc)
	//_ = oc.AsAdmin().WithoutNamespace().Run("delete").Args("-n", so.Namespace, "csv", csv).Execute()
	_ = oc.AsAdmin().WithoutNamespace().Run("delete").Args("-n", namespace, "csv", "-l", "operators.coreos.com/"+packageName+"."+namespace+"=").Execute()
	// do not remove namespace openshift-logging and openshift-operators-redhat, and preserve the operatorgroup as there may have several operators deployed in one namespace
	// for example: loki-operator
	if namespace != "openshift-logging" && namespace != "openshift-operators-redhat" && !strings.HasPrefix(namespace, "e2e-test-") {
		deleteNamespace(oc, namespace)
	}
}
