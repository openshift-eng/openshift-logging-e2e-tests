package azure

import (
	"fmt"
	"os"

	o "github.com/onsi/gomega"
	exutil "github.com/openshift/origin/test/extended/util"

	"github.com/openshift/openshift-logging-e2e-tests/internal/types/core/pod"
	"github.com/openshift/openshift-logging-e2e-tests/internal/types/observability"
)

// PatchLokiConfigIntoLokiSubscription patches CLIENT_ID, SUBSCRIPTION_ID, TENANT_ID AND REGION into
// the Loki subscription on Azure WIF clusters
func PatchLokiConfigIntoLokiSubscription(oc *exutil.CLI, azureSubscriptionID, identityClientID, region string) {
	patchConfig := `{
		"spec": {
			"config": {
				"env": [
					{
						"name": "CLIENTID",
						"value": "%s"
					},
					{
						"name": "TENANTID",
						"value": "%s"
					},
					{
						"name": "SUBSCRIPTIONID",
						"value": "%s"
					},
					{
						"name": "REGION",
						"value": "%s"
					}
				]
			}
		}
	}`

	err := oc.NotShowInfo().AsAdmin().WithoutNamespace().Run("patch").Args("sub", "loki-operator", "-n", observability.NamespaceLokiOperator, "-p", fmt.Sprintf(patchConfig, identityClientID, os.Getenv("AZURE_TENANT_ID"), azureSubscriptionID, region), "--type=merge").Execute()
	o.Expect(err).NotTo(o.HaveOccurred(), "Patching Loki Operator failed...")
	pod.WaitForReadyWithLabel(oc, observability.NamespaceLokiOperator, "name=loki-operator-controller-manager")
}

// PerformManagedIdentityAndSecretSetupForWIF performs creation of Managed Identity, Associated
// Federated credentials, Role assignment to the managed identity and object storage creation on Azure
func PerformManagedIdentityAndSecretSetupForWIF(oc *exutil.CLI, lokistackName, lokiStackNS, azureContainerName, lokiStackStorageSecretName string) {
	region, err := ClusterRegion(oc)
	o.Expect(err).NotTo(o.HaveOccurred())
	serviceAccountIssuer, err := oc.AsAdmin().WithoutNamespace().Run("get").Args("authentication.config", "cluster", "-o=jsonpath={.spec.serviceAccountIssuer}").Output()
	o.Expect(err).NotTo(o.HaveOccurred())
	resourceGroup, err := ClusterResourceGroup(oc)
	o.Expect(err).NotTo(o.HaveOccurred())

	azureSubscriptionID := os.Getenv("AZURE_SUBSCRIPTION_ID")
	cred := NewDefaultAzureCredential()

	identityClientID, identityPrincipalID := CreateManagedIdentity(cred, azureSubscriptionID, lokistackName, resourceGroup, region)
	CreateFederatedCredentialforLoki(cred, azureSubscriptionID, lokistackName, lokistackName, lokiStackNS, "openshift-logging-"+lokistackName, serviceAccountIssuer, resourceGroup)
	CreateFederatedCredentialforLoki(cred, azureSubscriptionID, lokistackName, lokistackName+"-ruler", lokiStackNS, "openshift-logging-"+lokistackName+"-ruler", serviceAccountIssuer, resourceGroup)
	AssignRoleToManagedIdentity(cred, azureSubscriptionID, identityPrincipalID)
	PatchLokiConfigIntoLokiSubscription(oc, azureSubscriptionID, identityClientID, region)
	storageAccountName := CreateStorageAccount(cred, azureSubscriptionID, resourceGroup, region)
	environment, storageAccountURISuffix := StorageAccountEnvAndDomain(oc)
	CreateBlobContainer(cred, storageAccountName, storageAccountURISuffix, azureContainerName)
	err = CreateLokiObjectStorageSecretForWIF(oc, lokiStackNS, lokiStackStorageSecretName, environment, azureContainerName, storageAccountName)
	o.Expect(err).NotTo(o.HaveOccurred())
}
