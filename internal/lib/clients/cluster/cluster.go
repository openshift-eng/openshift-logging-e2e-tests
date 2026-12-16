package cluster

import (
	"context"
	"errors"
	"fmt"
	"strings"

	exutil "github.com/openshift/origin/test/extended/util"
	"github.com/openshift/origin/test/extended/util/compat_otp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	e2e "k8s.io/kubernetes/test/e2e/framework"

	. "github.com/onsi/gomega"
)

// NetworkType retrieves the default network type for the cluster
func NetworkType(oc *exutil.CLI) string {
	output, err := oc.WithoutNamespace().AsAdmin().Run("get").Args("network.operator", "cluster", "-o=jsonpath={.spec.defaultNetwork.type}").Output()
	Expect(err).NotTo(HaveOccurred())
	return strings.ToLower(output)
}

// Domain returns the cluster domain
func Domain(oc *exutil.CLI) (string, error) {
	subDomain, err := oc.AsAdmin().WithoutNamespace().Run("get").Args("ingresses.config/cluster", "-ojsonpath={.spec.domain}").Output()
	if err != nil {
		return "", err
	}
	return subDomain, nil
}

// ID returns the id of the cluster or errors
func ID(oc *exutil.CLI) (string, error) {
	return oc.AsAdmin().WithoutNamespace().Run("get").Args("clusterversion/version", "-ojsonpath={.spec.clusterID}").Output()
}

func HasMaster(oc *exutil.CLI) bool {
	masterNodes, err := oc.AdminKubeClient().CoreV1().Nodes().List(context.Background(), metav1.ListOptions{LabelSelector: "node-role.kubernetes.io/master="})
	if err != nil {
		e2e.Logf("hit error when listing master Nodes: %v", err)
	}
	return len(masterNodes.Items) > 0
}

// IsFipsEnabled reports whether FIPS mode is enabled on the cluster.
// Check a worker node if FIPS is enabled if not able to check default to Kubeadmin file
func IsFipsEnabled(oc *exutil.CLI) bool {
	enabled, err := isFIPSFromNode(oc)
	if err != nil {
		e2e.Logf("FIPS check on the node failed, trying the install config: %v", err)
		enabled, err = exutil.IsFIPS(oc.AdminKubeClient().CoreV1())
		Expect(err).NotTo(HaveOccurred(), "can't determine FIPS mode: the node kernel check and the install config check both failed")
		e2e.Logf("install config reports fips=%v", enabled)
	}
	return enabled
}

// isFIPSFromNode reports the FIPS mode of a schedulable Linux worker node by
// reading the kernel indicator /proc/sys/crypto/fips_enabled in a node debug
// container.
func isFIPSFromNode(oc *exutil.CLI) (bool, error) {
	nodes, err := compat_otp.GetSchedulableLinuxWorkerNodes(oc)
	if err != nil {
		return false, fmt.Errorf("can't list schedulable Linux worker nodes: %w", err)
	}
	if len(nodes) == 0 {
		return false, errors.New("no schedulable Linux worker node found")
	}
	fips, err := compat_otp.DebugNode(oc, nodes[0].Name, "cat", "/proc/sys/crypto/fips_enabled")
	if err != nil {
		return false, fmt.Errorf("can't read /proc/sys/crypto/fips_enabled on node %s: %w", nodes[0].Name, err)
	}
	// The debug helper joins stdout and stderr with a newline, and the debug pod
	// writes its own messages to stderr. The sysctl value is the first line: "1"
	// when FIPS mode is enabled, "0" when it is not.
	value := strings.TrimSpace(strings.SplitN(fips, "\n", 2)[0])
	if value != "0" && value != "1" {
		return false, fmt.Errorf("unexpected output for /proc/sys/crypto/fips_enabled on node %s: %q", nodes[0].Name, fips)
	}
	enabled := value == "1"
	e2e.Logf("fips_enabled=%v on node %s", enabled, nodes[0].Name)
	return enabled, nil
}

// OIDCProvider for the cluster
func OIDCProvider(oc *exutil.CLI) (string, error) {
	oidc, err := oc.AsAdmin().WithoutNamespace().Run("get").Args("authentication.config", "cluster", "-o=jsonpath={.spec.serviceAccountIssuer}").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimPrefix(oidc, "https://"), nil
}

// InfrastructureName for the cluster For example:  anli922-jglp4
func InfrastructureName(oc *exutil.CLI) string {
	infrastructureName, err := oc.AsAdmin().WithoutNamespace().Run("get").Args("infrastructure/cluster", "-o=jsonpath={.status.infrastructureName}").Output()
	Expect(err).NotTo(HaveOccurred())
	return infrastructureName
}
