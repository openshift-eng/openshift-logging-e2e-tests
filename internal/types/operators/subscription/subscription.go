package subscription

import (
	exutil "github.com/openshift/origin/test/extended/util"

	"github.com/openshift/openshift-logging-e2e-tests/internal/types"
)

const (
	Kind = "subscription"
)

func Delete(oc *exutil.CLI, namespace, packageName string) error {
	return types.NewResource(Kind, packageName, namespace).Delete(oc)
}
