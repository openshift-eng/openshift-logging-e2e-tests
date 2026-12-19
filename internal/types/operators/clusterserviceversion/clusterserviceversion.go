package clusterserviceversion

import (
	"fmt"

	exutil "github.com/openshift/origin/test/extended/util"
)

const (
	Kind = "clusterserviceversion"
)

func Delete(oc *exutil.CLI, namespace, packageName string) error {
	lbl := fmt.Sprintf("operators.coreos.com/%s.%s=", packageName, namespace)
	return oc.AsAdmin().WithoutNamespace().Run("delete").Args("-n", namespace, Kind, "-l", lbl).Execute()
}
