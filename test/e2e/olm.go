package logging

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	g "github.com/onsi/ginkgo/v2"
	o "github.com/onsi/gomega"
	exutil "github.com/openshift/origin/test/extended/util"
	"github.com/openshift/origin/test/extended/util/compat_otp"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	e2e "k8s.io/kubernetes/test/e2e/framework"

	"github.com/openshift/openshift-logging-e2e-tests/test/e2e/testdata"
)

// PackageManifest gets the status filed of a packagemanifest
type PackageManifest struct {
	metav1.ObjectMeta `json:"metadata"`
	Status            struct {
		CatalogSource          string `json:"catalogSource"`
		CatalogSourceNamespace string `json:"catalogSourceNamespace"`
		Channels               []struct {
			CurrentCSV string `json:"currentCSV"`
			Name       string `json:"name"`
		} `json:"channels"`
		DefaultChannel string `json:"defaultChannel"`
	} `json:"status"`
}

// OperatorHub gets the status field of an operatorhub object
type OperatorHub struct {
	Status struct {
		Sources []struct {
			Disabled bool   `json:"disabled"`
			Name     string `json:"name"`
			Status   string `json:"status"`
		} `json:"sources"`
	} `json:"status"`
}

// SubscriptionObjects objects are used to create operators via OLM
type SubscriptionObjects struct {
	OperatorName       string
	Namespace          string
	OperatorGroup      string // the file used to create operator group
	Subscription       string // the file used to create subscription
	PackageName        string
	OperatorPodLabel   string               // The operator pod label which is used to select pod
	CatalogSource      CatalogSourceObjects `json:",omitzero"`
	SkipCaseWhenFailed bool                 // if true, the case will be skipped when operator is not ready, otherwise, the case will be marked as failed
}

// CatalogSourceObjects defines the source used to subscribe an operator
type CatalogSourceObjects struct {
	Channel         string `json:",omitempty"`
	SourceName      string `json:",omitempty"`
	SourceNamespace string `json:",omitempty"`
}

func (so *SubscriptionObjects) checkPackagemanifestBySource(oc *exutil.CLI) {
	args := []string{"-n", so.CatalogSource.SourceNamespace, "packagemanifests", "-l", "catalog=" + so.CatalogSource.SourceName}
	err := wait.PollUntilContextTimeout(context.Background(), 10*time.Second, 180*time.Second, true, func(context.Context) (done bool, err error) {
		packages, err := oc.AsAdmin().WithoutNamespace().Run("get").Args(args...).Output()
		if err != nil {
			if strings.Contains(err.Error(), "No resources found") || strings.Contains(err.Error(), "NotFound") {
				return false, nil
			}
			return false, err
		}
		if strings.Contains(packages, so.PackageName) {
			return true, nil
		}
		e2e.Logf("Waiting for packagemanifest/%s to appear", so.PackageName)
		return false, nil
	})
	if err != nil {
		if so.SkipCaseWhenFailed {
			g.Skip(fmt.Sprintf("Skip the case for can't find packagemanifest/%s", so.PackageName))
		} else {
			e2e.Failf("Packagemanifest %s is not available", so.PackageName)
		}
	}

	args = append(args, `-ojsonpath={.items[?(@.metadata.name=="`+so.PackageName+`")].status.channels[*].name}`)
	output, err := oc.AsAdmin().WithoutNamespace().Run("get").Args(args...).Output()
	if err != nil {
		e2e.Logf("Error fetching channels: %v", err)
	}
	channels := strings.Fields(output)
	if !contain(channels, so.CatalogSource.Channel) {
		e2e.Logf("Found channels %v from packagemanifest/%s, but wanted %s", channels, so.PackageName, so.CatalogSource.Channel)
		if so.SkipCaseWhenFailed {
			g.Skip(fmt.Sprintf("Skip the case for packagemanifest/%s doesn't have target channel %s", so.PackageName, so.CatalogSource.Channel))
		} else {
			e2e.Failf("Packagemanifest %s doesn't have target channel %s", so.PackageName, so.CatalogSource.Channel)
		}
	}
}

// setCatalogSourceObjects set the default values of channel, source Namespace and source name if they're not specified
func (so *SubscriptionObjects) setCatalogSourceObjects(oc *exutil.CLI) {
	// set channel
	if so.CatalogSource.Channel == "" {
		if targetChannel == "" {
			g.Fail("LOGGING_TEST_VERSION env var must be set before running this test suite")
		}
		so.CatalogSource.Channel = targetChannel
	}

	// set source Namespace
	if so.CatalogSource.SourceNamespace == "" {
		so.CatalogSource.SourceNamespace = "openshift-marketplace"
	}

	// set source and check if the packagemanifest exists or not
	if so.CatalogSource.SourceName != "" {
		so.checkPackagemanifestBySource(oc)
		return
	}

	output, err := oc.AsAdmin().WithoutNamespace().Run("get").Args("catsrc", "-n", so.CatalogSource.SourceNamespace, "-ojsonpath={.items[*].metadata.name}").Output()
	if err != nil {
		e2e.Logf("can't list catalog source in project %s: %v", so.CatalogSource.SourceNamespace, err)
	}
	catsrcs := strings.Fields(output)
	switch {
	case contain(catsrcs, "auto-release-app-registry"):
		if contain(catsrcs, "redhat-operators") {
			// do not subscribe source auto-release-app-registry as we want to test GAed logging in auto release jobs
			so.CatalogSource.SourceName = "redhat-operators"
			so.checkPackagemanifestBySource(oc)
		} else if so.SkipCaseWhenFailed {
			g.Skip("skip the case because the cluster doesn't have proper catalog source for logging")
		}
	case so.PackageName == "cluster-logging" && contain(catsrcs, "cluster-logging-operator-registry"):
		so.CatalogSource.SourceName = "cluster-logging-operator-registry"
		so.checkPackagemanifestBySource(oc)
	case so.PackageName == "loki-operator" && contain(catsrcs, "loki-operator-registry"):
		so.CatalogSource.SourceName = "loki-operator-registry"
		so.checkPackagemanifestBySource(oc)
	default:
		output, err1 := oc.AsAdmin().WithoutNamespace().Run("get").Args("-n", so.CatalogSource.SourceNamespace, "packagemanifests", "-l", "catalog!=community-operators,catalog!=certified-operators,catalog!=redhat-marketplace", "-ojsonpath={.items}").Output()
		if err1 != nil {
			if so.SkipCaseWhenFailed {
				g.Skip(fmt.Sprintf("Skip the case for can't list packagemanifests, hit error: %v", err1))
			} else {
				e2e.Failf("can't list packagemanifests, hit error: %v", err1)
			}
		}
		var list, filtered []PackageManifest
		if err := json.Unmarshal([]byte(output), &list); err != nil {
			e2e.Failf("can't parse packagemanifests: %v", err)
		}
		for _, pm := range list {
			if pm.Name == so.PackageName {
				filtered = append(filtered, pm)
			}
		}
		if len(filtered) == 0 {
			if so.SkipCaseWhenFailed {
				g.Skip(fmt.Sprintf("Skip the case for packagemanifest/%s doesn't exist in the cluster", so.PackageName))
			} else {
				e2e.Failf("can't find packagemanifest %s", so.PackageName)
			}
		}
		for _, p := range filtered {
			for _, c := range p.Status.Channels {
				if c.Name == so.CatalogSource.Channel {
					so.CatalogSource.SourceName = p.Status.CatalogSource
					so.CatalogSource.SourceNamespace = p.Status.CatalogSourceNamespace
					break
				}
			}
		}
		if so.CatalogSource.SourceName == "" {
			if so.SkipCaseWhenFailed {
				g.Skip(fmt.Sprintf("packagemanifests %s don't contain channel %s, skip the case", so.PackageName, so.CatalogSource.Channel))
			} else {
				e2e.Failf("packagemanifests %s don't contain channel %s", so.PackageName, so.CatalogSource.Channel)
			}
		}

	}
}

// SubscribeOperator is used to deploy operators
func (so *SubscriptionObjects) SubscribeOperator(oc *exutil.CLI) {
	// check if the Namespace exists, if it doesn't exist, create the Namespace
	if so.OperatorPodLabel == "" {
		so.OperatorPodLabel = "name=" + so.OperatorName
	}
	_, err := oc.AdminKubeClient().CoreV1().Namespaces().Get(context.Background(), so.Namespace, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			e2e.Logf("The project %s is not found, create it now...", so.Namespace)
			namespaceTemplate := testdata.FixturePath("logging", "subscription", "namespace.yaml")
			namespaceFile, err := processTemplate(oc, "-n", "default", "-f", namespaceTemplate, "-p", "NAMESPACE_NAME="+so.Namespace)
			o.Expect(err).NotTo(o.HaveOccurred())
			defer os.Remove(namespaceFile)
			err = wait.PollUntilContextTimeout(context.Background(), 5*time.Second, 60*time.Second, true, func(context.Context) (done bool, err error) {
				output, err := oc.AsAdmin().Run("apply").Args("-f", namespaceFile).Output()
				if err != nil {
					if strings.Contains(output, "AlreadyExists") {
						return true, nil
					}
					return false, err
				}
				return true, nil
			})
			compat_otp.AssertWaitPollNoErr(err, fmt.Sprintf("can't create project %s", so.Namespace))
		}
	}

	// check the operator group, if no object found, then create an operator group in the project
	og, err := oc.AsAdmin().WithoutNamespace().Run("get").Args("-n", so.Namespace, "og").Output()
	o.Expect(err).NotTo(o.HaveOccurred())
	msg := fmt.Sprintf("%v", og)
	if strings.Contains(msg, "No resources found") {
		// create operator group
		ogFile, err := processTemplate(oc, "-n", so.Namespace, "-f", so.OperatorGroup, "-p", "OG_NAME="+so.Namespace, "NAMESPACE="+so.Namespace)
		o.Expect(err).NotTo(o.HaveOccurred())
		defer os.Remove(ogFile)
		err = wait.PollUntilContextTimeout(context.Background(), 5*time.Second, 60*time.Second, true, func(context.Context) (done bool, err error) {
			output, err := oc.AsAdmin().Run("apply").Args("-f", ogFile, "-n", so.Namespace).Output()
			if err != nil {
				if strings.Contains(output, "AlreadyExists") {
					return true, nil
				}
				return false, err
			}
			return true, nil
		})
		compat_otp.AssertWaitPollNoErr(err, fmt.Sprintf("can't create operatorgroup %s in %s project", so.Namespace, so.Namespace))
	}

	// check subscription, if there is no subscription objets, then create one
	installedPackages, err := oc.AsAdmin().WithoutNamespace().Run("get").Args("sub", "-n", so.Namespace, "-ojsonpath={.items[*].spec.name}").Output()
	if err != nil {
		if so.SkipCaseWhenFailed {
			g.Skip("can't get subscriptions: " + err.Error() + ", skip the case")
		} else {
			e2e.Failf("can't get subscriptions: %v", err)
		}
	} else {
		if strings.Contains(installedPackages, so.PackageName) {
			e2e.Logf("operator %s is already installed", so.PackageName)
		} else {
			so.setCatalogSourceObjects(oc)
			e2e.Logf("subscribe operator %s to source %s", so.OperatorName, so.CatalogSource.SourceName)
			// create subscription object
			subscriptionFile, err := processTemplate(oc, "-n", so.Namespace, "-f", so.Subscription, "-p", "PACKAGE_NAME="+so.PackageName, "NAMESPACE="+so.Namespace, "CHANNEL="+so.CatalogSource.Channel, "SOURCE="+so.CatalogSource.SourceName, "SOURCE_NAMESPACE="+so.CatalogSource.SourceNamespace)
			if err != nil {
				if so.SkipCaseWhenFailed {
					g.Skip("hit error when processing subscription template: " + err.Error() + ", skip the case")
				} else {
					e2e.Failf("hit error when processing subscription template: %v", err)
				}
			}
			defer os.Remove(subscriptionFile)
			err = wait.PollUntilContextTimeout(context.Background(), 5*time.Second, 60*time.Second, true, func(context.Context) (done bool, err error) {
				output, err := oc.AsAdmin().Run("apply").Args("-f", subscriptionFile, "-n", so.Namespace).Output()
				if err != nil {
					if strings.Contains(output, "AlreadyExists") {
						return true, nil
					}
					return false, err
				}
				return true, nil
			})
			if err != nil {
				if so.SkipCaseWhenFailed {
					g.Skip("hit error when creating subscription, skip the case")
				} else {
					e2e.Failf("hit error when creating subscription")
				}
			}
			compat_otp.AssertWaitPollNoErr(err, fmt.Sprintf("can't create subscription %s in %s project", so.PackageName, so.Namespace))
			// check status in subscription
			err = wait.PollUntilContextTimeout(context.Background(), 5*time.Second, 120*time.Second, true, func(context.Context) (done bool, err error) {
				output, err := oc.AsAdmin().WithoutNamespace().Run("get").Args("-n", so.Namespace, "sub", so.PackageName, `-ojsonpath={.status.state}`).Output()
				if err != nil {
					e2e.Logf("error getting subscription/%s: %v", so.PackageName, err)
					return false, nil
				}
				return strings.Contains(output, "AtLatestKnown"), nil
			})
			if err != nil {
				out, _ := oc.AsAdmin().WithoutNamespace().Run("get").Args("-n", so.Namespace, "sub", so.PackageName, `-ojsonpath={.status.conditions}`).Output()
				e2e.Logf("subscription/%s is not ready, conditions: %v", so.PackageName, out)
				if so.SkipCaseWhenFailed {
					g.Skip(fmt.Sprintf("Skip the case for the operator %s is not ready", so.OperatorName))
				} else {
					e2e.Failf("can't deploy operator %s", so.OperatorName)
				}
			}
		}
	}

	// check pod status
	err = wait.PollUntilContextTimeout(context.Background(), 5*time.Second, 240*time.Second, true, func(context.Context) (done bool, err error) {
		pods, err := oc.AdminKubeClient().CoreV1().Pods(so.Namespace).List(context.Background(), metav1.ListOptions{LabelSelector: so.OperatorPodLabel})
		if err != nil {
			e2e.Logf("Hit error %v when getting pods", err)
			return false, nil
		}
		if len(pods.Items) == 0 {
			e2e.Logf("Waiting for pod with label %s to appear\n", so.OperatorPodLabel)
			return false, nil
		}
		ready := true
		for _, pod := range pods.Items {
			if pod.Status.Phase != "Running" {
				ready = false
				e2e.Logf("Pod %s is not running: %v", pod.Name, pod.Status.Phase)
				break
			}
			for _, containerStatus := range pod.Status.ContainerStatuses {
				if !containerStatus.Ready {
					ready = false
					e2e.Logf("Container %s in pod %s is not ready", containerStatus.Name, pod.Name)
					break
				}
			}
		}
		return ready, nil
	})
	if err != nil {
		_ = oc.AsAdmin().WithoutNamespace().Run("get").Args("pod", "-n", so.Namespace, "-l", so.OperatorPodLabel).Execute()
		podStatus, _ := oc.AsAdmin().WithoutNamespace().Run("get").Args("pod", "-n", so.Namespace, "-l", so.OperatorPodLabel, "-ojsonpath={.items[*].status.conditions}").Output()
		containerStatus, _ := oc.AsAdmin().WithoutNamespace().Run("get").Args("pod", "-n", so.Namespace, "-l", so.OperatorPodLabel, "-ojsonpath={.items[*].status.containerStatuses}").Output()
		e2e.Logf("pod with label %s is not ready:\nconditions: %s\ncontainer status: %s", so.OperatorPodLabel, podStatus, containerStatus)
		if so.SkipCaseWhenFailed {
			g.Skip(fmt.Sprintf("Skip the case for the operator %s is not ready", so.OperatorName))
		} else {
			e2e.Failf("can't deploy operator %s", so.OperatorName)
		}
	}
}

func (so *SubscriptionObjects) uninstallOperator(oc *exutil.CLI) {
	//csv, _ := oc.AsAdmin().WithoutNamespace().Run("get").Args("-n", so.Namespace, "sub/"+so.PackageName, "-ojsonpath={.status.installedCSV}").Output()
	resource{"subscription", so.PackageName, so.Namespace}.clear(oc)
	//_ = oc.AsAdmin().WithoutNamespace().Run("delete").Args("-n", so.Namespace, "csv", csv).Execute()
	_ = oc.AsAdmin().WithoutNamespace().Run("delete").Args("-n", so.Namespace, "csv", "-l", "operators.coreos.com/"+so.PackageName+"."+so.Namespace+"=").Execute()
	// do not remove Namespace openshift-logging and openshift-operators-redhat, and preserve the operatorgroup as there may have several operators deployed in one Namespace
	// for example: loki-operator
	if so.Namespace != "openshift-logging" && so.Namespace != "openshift-operators-redhat" && !strings.HasPrefix(so.Namespace, "e2e-test-") {
		deleteNamespace(oc, so.Namespace)
	}
}

func (so *SubscriptionObjects) getInstalledCSV(oc *exutil.CLI) string {
	installedCSV, err := oc.AsAdmin().WithoutNamespace().Run("get").Args("-n", so.Namespace, "sub", so.PackageName, "-ojsonpath={.status.installedCSV}").Output()
	o.Expect(err).NotTo(o.HaveOccurred())
	return installedCSV
}
