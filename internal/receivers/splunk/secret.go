package splunk

import (
	o "github.com/onsi/gomega"
	"github.com/openshift/openshift-logging-e2e-tests/internal/types"
	exutil "github.com/openshift/origin/test/extended/util"
)

// ToSplunkSecret The secret used in CLF to splunk server
type ToSplunkSecret struct {
	Name       string // The secret name
	Namespace  string // The namespace where secret will be created
	HecToken   string // The Splunk hec_token
	CaFile     string // The collector ca_file
	KeyFile    string // The collector Key File
	CertFile   string // The collector cert File
	Passphrase string // The passphase for the collect key
}

func NewSecret(namespace, name string, init ...func(*ToSplunkSecret)) *ToSplunkSecret {
	s := &ToSplunkSecret{
		Namespace: namespace,
		Name:      name,
	}
	for _, f := range init {
		f(s)
	}
	return s
}

// Create the secret which is used in CLF
func (toSp *ToSplunkSecret) Create(oc *exutil.CLI) {
	secretArgs := []string{"secret", "generic", toSp.Name, "-n", toSp.Namespace}

	if toSp.HecToken != "" {
		secretArgs = append(secretArgs, "--from-literal=hecToken="+toSp.HecToken)
	}
	if toSp.CaFile != "" {
		secretArgs = append(secretArgs, "--from-file=ca-bundle.crt="+toSp.CaFile)
	}
	if toSp.KeyFile != "" {
		secretArgs = append(secretArgs, "--from-file=tls.key="+toSp.KeyFile)
	}
	if toSp.CertFile != "" {
		secretArgs = append(secretArgs, "--from-file=tls.crt="+toSp.CertFile)
	}
	if toSp.Passphrase != "" {
		secretArgs = append(secretArgs, "--from-literal=passphrase="+toSp.Passphrase)
	}
	err := oc.AsAdmin().WithoutNamespace().Run("create").Args(secretArgs...).Execute()
	o.Expect(err).NotTo(o.HaveOccurred())
}

func (toSp *ToSplunkSecret) Delete(oc *exutil.CLI) {
	_ = types.NewResource("secret", toSp.Name, toSp.Namespace).Clear(oc)
}
