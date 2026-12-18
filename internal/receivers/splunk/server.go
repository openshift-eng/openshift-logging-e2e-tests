package splunk

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	o "github.com/onsi/gomega"
	exutil "github.com/openshift/origin/test/extended/util"
	"k8s.io/apimachinery/pkg/util/wait"
	e2e "k8s.io/kubernetes/test/e2e/framework"

	"github.com/openshift/openshift-logging-e2e-tests/internal/lib/clients/cluster"
	libhttp "github.com/openshift/openshift-logging-e2e-tests/internal/lib/net/http"
	"github.com/openshift/openshift-logging-e2e-tests/internal/lib/random"
	"github.com/openshift/openshift-logging-e2e-tests/internal/types"
	"github.com/openshift/openshift-logging-e2e-tests/internal/types/apps/statefulset"
	"github.com/openshift/openshift-logging-e2e-tests/test/e2e/testdata"
)

// SplunkPodServer is a splunk server deployed as a pod on Openshift
type SplunkPodServer struct {
	Name          string // The splunk name, default: splunk-s1-standalone
	Namespace     string // The namespace where splunk is deployed in, default: splunk-aosqe
	AuthType      string // http(insecure http),tls_clientauth,tls_serveronly. Note: when authType==http, you can still access splunk via https://${splunk_route}
	Version       string // The splunk version: 8.2 or 9.0, default: 9.0
	HecToken      string // hec_token
	AdminUser     string // admin user
	AdminPassword string // admin Password
	ServiceName   string // http service name
	HecRoute      string // hec route
	WebRoute      string // web route
	SplunkdRoute  string // splunkd route
	CaFile        string // The ca File
	KeyFile       string // The Key File
	CertFile      string // The cert File
	Passphrase    string // The passphase
}

const (
	AuthType              = "http"
	AuthTypeTlsServerOnly = "tls_serveronly"
	AuthTypeTlsClientAuth = "tls_clientauth"
)

func (s *SplunkPodServer) CheckLogs(query string) bool {
	e2e.Logf("Splunk query: %s", query)
	err := wait.PollUntilContextTimeout(context.Background(), 30*time.Second, 180*time.Second, true, func(context.Context) (done bool, err error) {
		searchID, err := s.RequestSearchTask(query)
		if err != nil {
			e2e.Logf("error getting search ID: %v", err)
			return false, nil
		}
		searchResult, err := s.GetSearchResult(searchID)
		if err != nil {
			e2e.Logf("hit error when querying logs with %s: %v, try next round", query, err)
			return false, nil
		}
		if searchResult == nil || len(searchResult.Results) == 0 {
			e2e.Logf("no logs found for the query: %s, try next round", query)
			return false, nil
		}
		e2e.Logf("found records for the query: %s", query)
		return true, nil
	})

	return err == nil
}

func (s *SplunkPodServer) AuditLogFound() bool {
	return s.CheckLogs("log_type=audit|head 1")
}

func (s *SplunkPodServer) AnyLogFound() bool {
	for _, logType := range []string{"infrastructure", "application", "audit"} {
		if s.CheckLogs("log_type=" + logType + "|head 1") {
			return true
		}
	}
	return false
}

func (s *SplunkPodServer) AllQueryFound(queries []string) bool {
	if len(queries) == 0 {
		queries = []string{
			"log_type=application|head 1",
			"log_type=\"infrastructure\" SYSTEMD_INVOCATION_ID |head 1",
			"log_type=\"infrastructure\" container_image|head 1",
			"log_type=\"audit\" .linux-audit.log|head 1",
			"log_type=\"audit\" .ovn-audit.log|head 1",
			"log_type=\"audit\" .k8s-audit.log|head 1",
			"log_type=\"audit\" .openshift-audit.log|head 1",
		}
	}
	// return false if any query fail
	foundAll := true
	for _, query := range queries {
		if !s.CheckLogs(query) {
			foundAll = false
		}
	}
	return foundAll
}

func (s *SplunkPodServer) AllTypeLogsFound() bool {
	queries := []string{
		"log_type=\"infrastructure\" SYSTEMD_INVOCATION_ID |head 1",
		"log_type=\"infrastructure\" container_image|head 1",
		"log_type=application|head 1",
		"log_type=audit|head 1",
	}
	return s.AllQueryFound(queries)
}

func (s *SplunkPodServer) GetSearchResult(searchID string) (*SplunkSearchResult, error) {
	h := make(http.Header)
	h.Add("Content-Type", "application/json")
	h.Add(
		"Authorization",
		"Basic "+base64.StdEncoding.EncodeToString([]byte(s.AdminUser+":"+s.AdminPassword)),
	)
	params := url.Values{}
	params.Add("output_mode", "json")

	var searchResult *SplunkSearchResult

	resp, err1 := libhttp.DoRequest(h, "https://"+s.SplunkdRoute, "/services/search/jobs/"+searchID+"/results", params.Encode(), "GET", true, 5, nil, 200)
	if err1 != nil {
		return nil, fmt.Errorf("failed to get response: %w", err1)
	}

	err2 := json.Unmarshal(resp, &searchResult)
	if err2 != nil {
		return nil, fmt.Errorf("failed to unmarshal splunk response: %w", err2)
	}
	return searchResult, nil
}

func (s *SplunkPodServer) SearchLogs(query string) (*SplunkSearchResult, error) {
	searchID, err := s.RequestSearchTask(query)
	if err != nil {
		return nil, fmt.Errorf("error getting search ID: %w", err)
	}
	return s.GetSearchResult(searchID)
}

func (s *SplunkPodServer) RequestSearchTask(query string) (string, error) {
	h := make(http.Header)
	h.Add("Content-Type", "application/json")
	h.Add(
		"Authorization",
		"Basic "+base64.StdEncoding.EncodeToString([]byte(s.AdminUser+":"+s.AdminPassword)),
	)
	params := url.Values{}
	params.Set("search", "search "+query)

	resp, err := libhttp.DoRequest(h, "https://"+s.SplunkdRoute, "/services/search/jobs", "", "POST", true, 2, strings.NewReader(params.Encode()), 201)
	if err != nil {
		return "", err
	}

	resmap := SplunkSearchResp{}
	err = xml.Unmarshal(resp, &resmap)
	if err != nil {
		return "", err
	}
	return resmap.Sid, nil
}

// NewServer creates a new SplunkPodServer deployed as a pod on OpenShift.
// The init funcs run first and may set any field; then defaults are applied
// for anything left unset (auth type http, version 9.0) and the credentials
// and service name are generated.
func NewServer(namespace, name string, inits ...func(server *SplunkPodServer)) *SplunkPodServer {
	s := &SplunkPodServer{
		Name:      name,
		Namespace: namespace,
	}
	for _, init := range inits {
		init(s)
	}
	if s.Name == "" {
		s.Name = "splunk-default"
	}
	// authType must be one of "http|tls_clientauth|tls_serveronly"
	// Note: when authType==http, you can still access splunk via https://${splunk_route}
	if s.AuthType == "" {
		s.AuthType = AuthType
	}
	if s.Version == "" {
		s.Version = "9.0"
	}
	s.AdminUser = "admin"
	s.AdminPassword = random.String()
	s.HecToken = uuid.New().String()
	// https://idelta.co.uk/generate-hec-tokens-with-python/,https://docs.splunk.com/Documentation/SplunkCloud/9.0.2209/Security/Passwordbestpracticesforadministrators
	s.ServiceName = s.Name + "-0"

	// Exit if anyone of caFile, keyFile,CertFile is null
	if s.AuthType == AuthTypeTlsClientAuth || s.AuthType == AuthTypeTlsServerOnly {
		o.Expect(s.CaFile).ToNot(o.Equal(""))
		o.Expect(s.KeyFile).ToNot(o.Equal(""))
		o.Expect(s.CertFile).ToNot(o.Equal(""))
	}
	return s
}

// ServiceHost returns the DNS host of the HEC service, e.g. splunk-0.splunk-aosqe.svc
func (s *SplunkPodServer) ServiceHost() string {
	return s.ServiceName + "." + s.Namespace + ".svc"
}

// ServiceURL returns the endpoint of the HEC service; http for the insecure
// auth type, https for the tls auth types
func (s *SplunkPodServer) ServiceURL() string {
	scheme := "https"
	if s.AuthType == AuthType {
		scheme = "http"
	}
	return fmt.Sprintf("%s://%s:8088", scheme, s.ServiceHost())
}

func (s *SplunkPodServer) Deploy(oc *exutil.CLI) {
	// Get route URL of splunk service
	appDomain, err := cluster.Domain(oc)
	o.Expect(err).NotTo(o.HaveOccurred())
	// splunkd route URL
	s.SplunkdRoute = s.Name + "-splunkd-" + s.Namespace + "." + appDomain
	// splunkd hec URL
	s.HecRoute = s.Name + "-hec-" + s.Namespace + "." + appDomain
	s.WebRoute = s.Name + "-web-" + s.Namespace + "." + appDomain

	err = oc.AsAdmin().WithoutNamespace().Run("label").Args("namespace", s.Namespace,
		"pod-security.kubernetes.io/enforce=baseline",
		"security.openshift.io/scc.podSecurityLabelSync=false",
		"--overwrite").Execute()
	o.Expect(err).NotTo(o.HaveOccurred())

	err = oc.AsAdmin().WithoutNamespace().Run("adm").Args("policy", "add-scc-to-user", "nonroot", "-z", "default", "-n", s.Namespace).Execute()
	o.Expect(err).NotTo(o.HaveOccurred())

	// Create secret used by splunk
	switch s.AuthType {
	case "http":
		s.DeployHTTPSplunk(oc)
	case "tls_clientauth":
		s.DeployCustomCertClientForceSplunk(oc)
	case "tls_serveronly":
		s.DeployCustomCertSplunk(oc)
	default:
		s.DeployHTTPSplunk(oc)
	}
	// In general, it take 1 minutes to be started, here wait 30second before call  waitForStatefulsetReady
	time.Sleep(30 * time.Second)
	statefulset.WaitForPodsToBeReady(oc, s.Namespace, s.Name)
}

func (s *SplunkPodServer) DeployHTTPSplunk(oc *exutil.CLI) {
	filePath := testdata.FixturePath("logging", "external-log-stores", "splunk")
	// Create secret for splunk Statefulset
	secretTemplate := filepath.Join(filePath, "secret_splunk_template.yaml")
	secret := types.NewResource("secret", s.Name, s.Namespace)
	err := secret.ApplyFromTemplate(oc, "-f", secretTemplate, "-p", "NAME="+secret.Name, "-p", "HEC_TOKEN="+s.HecToken, "-p", "PASSWORD="+s.AdminPassword)
	o.Expect(err).NotTo(o.HaveOccurred())

	// create splunk StatefulSet
	statefulsetTemplate := filepath.Join(filePath, "statefulset_splunk-"+s.Version+"_template.yaml")
	splunkSfs := types.NewResource("StatefulSet", s.Name, s.Namespace)
	err = splunkSfs.ApplyFromTemplate(oc, "-f", statefulsetTemplate, "-p", "NAME="+s.Name)
	o.Expect(err).NotTo(o.HaveOccurred())

	// create route for splunk service
	routeHecTemplate := filepath.Join(filePath, "route-edge_splunk_template.yaml")
	routeHec := types.NewResource("route", s.Name+"-hec", s.Namespace)
	err = routeHec.ApplyFromTemplate(oc, "-f", routeHecTemplate, "-p", "NAME="+routeHec.Name, "-p", "SERVICE_NAME="+s.ServiceName, "-p", "PORT_NAME=http-hec", "-p", "ROUTE_HOST="+s.HecRoute)
	o.Expect(err).NotTo(o.HaveOccurred())

	routeSplunkdTemplate := filepath.Join(filePath, "route-passthrough_splunk_template.yaml")
	routeSplunkd := types.NewResource("route", s.Name+"-splunkd", s.Namespace)
	err = routeSplunkd.ApplyFromTemplate(oc, "-f", routeSplunkdTemplate, "-p", "NAME="+routeSplunkd.Name, "-p", "SERVICE_NAME="+s.ServiceName, "-p", "PORT_NAME=https-splunkd", "-p", "ROUTE_HOST="+s.SplunkdRoute)
	o.Expect(err).NotTo(o.HaveOccurred())
}

func (s *SplunkPodServer) GenHecPemFile(hecFile string) error {
	dat1, err := os.ReadFile(s.CertFile)
	if err != nil {
		e2e.Logf("Can not find the certFile %s", s.CertFile)
		return err
	}
	dat2, err := os.ReadFile(s.KeyFile)
	if err != nil {
		e2e.Logf("Can not find the keyFile %s", s.KeyFile)
		return err
	}
	dat3, err := os.ReadFile(s.CaFile)
	if err != nil {
		e2e.Logf("Can not find the caFile %s", s.CaFile)
		return err
	}

	buf := []byte{}
	buf = append(buf, dat1...)
	buf = append(buf, dat2...)
	buf = append(buf, dat3...)
	err = os.WriteFile(hecFile, buf, 0o644)
	return err
}

func (s *SplunkPodServer) DeployCustomCertSplunk(oc *exutil.CLI) {
	// Create basic secret content for splunk Statefulset
	filePath := testdata.FixturePath("logging", "external-log-stores", "splunk")
	secretTemplate := filepath.Join(filePath, "secret_tls_splunk_template.yaml")
	if s.Passphrase != "" {
		secretTemplate = filepath.Join(filePath, "secret_tls_passphrase_splunk_template.yaml")
	}
	secret := types.NewResource("secret", s.Name, s.Namespace)
	if s.Passphrase != "" {
		err := secret.ApplyFromTemplate(oc, "-f", secretTemplate, "-p", "NAME="+secret.Name, "-p", "HEC_TOKEN="+s.HecToken, "-p", "PASSWORD="+s.AdminPassword, "-p", "PASSPHASE="+s.Passphrase)
		o.Expect(err).NotTo(o.HaveOccurred())
	} else {
		err := secret.ApplyFromTemplate(oc, "-f", secretTemplate, "-p", "NAME="+secret.Name, "-p", "HEC_TOKEN="+s.HecToken, "-p", "PASSWORD="+s.AdminPassword)
		o.Expect(err).NotTo(o.HaveOccurred())
	}

	// HEC need all in one PEM file.
	hecPemFile := "/tmp/" + random.String() + "hecAllKeys.crt"
	defer os.Remove(hecPemFile)
	err := s.GenHecPemFile(hecPemFile)
	o.Expect(err).NotTo(o.HaveOccurred())

	// The secret will be mounted into splunk pods and used in server.conf,inputs.conf
	args := []string{"data", "secret/" + secret.Name, "-n", secret.Namespace}
	args = append(args, "--from-file=hec.pem="+hecPemFile)
	args = append(args, "--from-file=ca.pem="+s.CaFile)
	args = append(args, "--from-file=key.pem="+s.KeyFile)
	args = append(args, "--from-file=cert.pem="+s.CertFile)
	if s.Passphrase != "" {
		args = append(args, "--from-literal=passphrase="+s.Passphrase)
	}
	err = oc.AsAdmin().WithoutNamespace().Run("set").Args(args...).Execute()
	o.Expect(err).NotTo(o.HaveOccurred())

	// create splunk StatefulSet
	statefulsetTemplate := filepath.Join(filePath, "statefulset_splunk-"+s.Version+"_template.yaml")
	splunkSfs := types.NewResource("StatefulSet", s.Name, s.Namespace)
	err = splunkSfs.ApplyFromTemplate(oc, "-f", statefulsetTemplate, "-p", "NAME="+splunkSfs.Name)
	o.Expect(err).NotTo(o.HaveOccurred())

	// create route for splunk service
	routeHecTemplate := filepath.Join(filePath, "route-passthrough_splunk_template.yaml")
	routeHec := types.NewResource("route", s.Name+"-hec", s.Namespace)
	err = routeHec.ApplyFromTemplate(oc, "-f", routeHecTemplate, "-p", "NAME="+routeHec.Name, "-p", "SERVICE_NAME="+s.ServiceName, "-p", "PORT_NAME=http-hec", "-p", "ROUTE_HOST="+s.HecRoute)
	o.Expect(err).NotTo(o.HaveOccurred())

	routeSplunkdTemplate := filepath.Join(filePath, "route-passthrough_splunk_template.yaml")
	routeSplunkd := types.NewResource("route", s.Name+"-splunkd", s.Namespace)
	err = routeSplunkd.ApplyFromTemplate(oc, "-f", routeSplunkdTemplate, "-p", "NAME="+routeSplunkd.Name, "-p", "SERVICE_NAME="+s.ServiceName, "-p", "PORT_NAME=https-splunkd", "-p", "ROUTE_HOST="+s.SplunkdRoute)
	o.Expect(err).NotTo(o.HaveOccurred())
}

func (s *SplunkPodServer) DeployCustomCertClientForceSplunk(oc *exutil.CLI) {
	// Create secret for splunk Statefulset
	filePath := testdata.FixturePath("logging", "external-log-stores", "splunk")
	secretTemplate := filepath.Join(filePath, "secret_tls_splunk_template.yaml")
	if s.Passphrase != "" {
		secretTemplate = filepath.Join(filePath, "secret_tls_passphrase_splunk_template.yaml")
	}
	secret := types.NewResource("secret", s.Name, s.Namespace)
	if s.Passphrase != "" {
		err := secret.ApplyFromTemplate(oc, "-f", secretTemplate, "-p", "NAME="+secret.Name, "-p", "HEC_TOKEN="+s.HecToken, "-p", "PASSWORD="+s.AdminPassword, "-p", "HEC_CLIENTAUTH=True", "-p", "PASSPHASE="+s.Passphrase)
		o.Expect(err).NotTo(o.HaveOccurred())
	} else {
		err := secret.ApplyFromTemplate(oc, "-f", secretTemplate, "-p", "NAME="+secret.Name, "-p", "HEC_TOKEN="+s.HecToken, "-p", "PASSWORD="+s.AdminPassword, "-p", "HEC_CLIENTAUTH=True")
		o.Expect(err).NotTo(o.HaveOccurred())
	}

	// HEC need all in one PEM file.
	hecPemFile := "/tmp/" + random.String() + "hecAllKeys.crt"
	defer os.Remove(hecPemFile)
	err := s.GenHecPemFile(hecPemFile)
	o.Expect(err).NotTo(o.HaveOccurred())

	// The secret will be mounted into splunk pods and used in server.conf,inputs.conf
	secretArgs := []string{"data", "secret/" + secret.Name, "-n", secret.Namespace}
	secretArgs = append(secretArgs, "--from-file=hec.pem="+hecPemFile)
	secretArgs = append(secretArgs, "--from-file=ca.pem="+s.CaFile)
	secretArgs = append(secretArgs, "--from-file=key.pem="+s.KeyFile)
	secretArgs = append(secretArgs, "--from-file=cert.pem="+s.CertFile)
	if s.Passphrase != "" {
		secretArgs = append(secretArgs, "--from-literal=passphrase="+s.Passphrase)
	}
	err = oc.AsAdmin().WithoutNamespace().Run("set").Args(secretArgs...).Execute()
	o.Expect(err).NotTo(o.HaveOccurred())

	// create splunk StatefulSet
	statefulsetTemplate := filepath.Join(filePath, "statefulset_splunk-"+s.Version+"_template.yaml")
	splunkSfs := types.NewResource("StatefulSet", s.Name, s.Namespace)
	err = splunkSfs.ApplyFromTemplate(oc, "-f", statefulsetTemplate, "-p", "NAME="+splunkSfs.Name)
	o.Expect(err).NotTo(o.HaveOccurred())

	// create route for splunk service
	routeHecTemplate := filepath.Join(filePath, "route-passthrough_splunk_template.yaml")
	routeHec := types.NewResource("route", s.Name+"-hec", s.Namespace)
	err = routeHec.ApplyFromTemplate(oc, "-f", routeHecTemplate, "-p", "NAME="+routeHec.Name, "-p", "SERVICE_NAME="+s.ServiceName, "-p", "PORT_NAME=http-hec", "-p", "ROUTE_HOST="+s.HecRoute)
	o.Expect(err).NotTo(o.HaveOccurred())

	routeSplunkdTemplate := filepath.Join(filePath, "route-passthrough_splunk_template.yaml")
	routeSplunkd := types.NewResource("route", s.Name+"-splunkd", s.Namespace)
	err = routeSplunkd.ApplyFromTemplate(oc, "-f", routeSplunkdTemplate, "-p", "NAME="+routeSplunkd.Name, "-p", "SERVICE_NAME="+s.ServiceName, "-p", "PORT_NAME=https-splunkd", "-p", "ROUTE_HOST="+s.SplunkdRoute)
	o.Expect(err).NotTo(o.HaveOccurred())
}

func (s *SplunkPodServer) Destroy(oc *exutil.CLI) {
	oc.AsAdmin().WithoutNamespace().Run("delete").Args("route", s.Name+"-hec", "-n", s.Namespace).Execute()
	oc.AsAdmin().WithoutNamespace().Run("delete").Args("route", s.Name+"-splunkd", "-n", s.Namespace).Execute()
	oc.AsAdmin().WithoutNamespace().Run("delete").Args("statefulset", s.Name, "-n", s.Namespace).Execute()
	oc.AsAdmin().WithoutNamespace().Run("delete").Args("secret", s.Name, "-n", s.Namespace).Execute()
	oc.AsAdmin().WithoutNamespace().Run("adm").Args("policy", "remove-scc-from-user", "nonroot", "-z", "default", "-n", s.Namespace).Execute()
}

// createIndexes adds custom index(es) into splunk
func (s *SplunkPodServer) CreateIndexes(oc *exutil.CLI, indexes ...string) error {
	splunkPod, err := oc.AsAdmin().WithoutNamespace().Run("get").Args("-n", s.Namespace, "pod", "-l", "app.kubernetes.io/instance="+s.Name, "-ojsonpath={.items[0].metadata.name}").Output()
	if err != nil {
		return fmt.Errorf("error getting splunk pod: %w", err)
	}
	for _, index := range indexes {
		// curl -k -u admin:gjc2t9jx  https://localhost:8089/servicesNS/admin/search/data/indexes -d name=devtutorial
		cmd := "curl -k -u admin:" + s.AdminPassword + " https://localhost:8089/servicesNS/admin/search/data/indexes -d name=" + index
		stdout, err := oc.NotShowInfo().AsAdmin().WithoutNamespace().Run("exec").Args("-n", s.Namespace, splunkPod, "--", "/bin/sh", "-x", "-c", cmd).Output()
		if err != nil {
			e2e.Logf("query output: %v", stdout)
			return fmt.Errorf("can't create index %s, error: %w", index, err)
		}
	}
	return nil
}
