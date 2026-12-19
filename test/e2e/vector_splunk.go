package logging

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	g "github.com/onsi/ginkgo/v2"
	o "github.com/onsi/gomega"
	exutil "github.com/openshift/origin/test/extended/util"
	compat_otp "github.com/openshift/origin/test/extended/util/compat_otp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	e2e "k8s.io/kubernetes/test/e2e/framework"

	"github.com/openshift/openshift-logging-e2e-tests/internal/receivers/splunk"
	"github.com/openshift/openshift-logging-e2e-tests/internal/suite/certificates"
	"github.com/openshift/openshift-logging-e2e-tests/internal/suite/labels"
	"github.com/openshift/openshift-logging-e2e-tests/internal/types/observability"
	"github.com/openshift/openshift-logging-e2e-tests/test/e2e/testdata"
)

var _ = g.Describe("[sig-openshift-logging] Logging NonPreRelease", func() {
	defer g.GinkgoRecover()
	var (
		oc             = exutil.NewCLIWithoutNamespace("vector-splunk")
		loggingBaseDir string
	)
	g.Context("Log Forward to Splunk", func() {
		// author anli@redhat.com
		g.BeforeEach(func() {
			nodes, err := oc.AdminKubeClient().CoreV1().Nodes().List(context.Background(), metav1.ListOptions{LabelSelector: "kubernetes.io/os=linux,kubernetes.io/arch=amd64"})
			if err != nil || len(nodes.Items) == 0 {
				g.Skip("Skip for the cluster doesn't have amd64 node")
			}

			loggingBaseDir = testdata.FixturePath("logging")
			DeployClusterLoggingOperator(oc)
		})

		// port=unknown - no data in BigQuery last 60 days
		g.It("Author:anli-High-54980-Vector forward logs to Splunk 9.0 over HTTP[CLO]", g.Label(labels.ComponentCLO, labels.OutputSplunk), func() {
			oc.SetupProject()
			splunkProject := oc.Namespace()
			sp := splunk.NewServer(splunkProject, "default-http")
			// The secret used in CLF to splunk server
			clfSecret := splunk.NewSecret(splunkProject, "to-splunk-secret-54980", func(s *splunk.ToSplunkSecret) {
				s.HecToken = sp.HecToken
			})
			clf := observability.NewClusterLogForwarder(oc, "clf-54980", splunkProject).
				CollectFromApplicationLogs().
				CollectFromAuditLogs().
				CollectFromInfrastructureLogs().
				ToSplunk("splunk.yaml",
					observability.WithURL(sp.ServiceURL()),
					observability.WithSecret(clfSecret.Name),
					observability.WithIndex("main"),
				)

			josnLogTemplate := filepath.Join(loggingBaseDir, "generatelog", "container_json_log_template.json")

			g.By("Deploy splunk")
			defer sp.Destroy(oc)
			sp.Deploy(oc)

			g.By("create clusterlogforwarder")
			defer clfSecret.Delete(oc)
			clfSecret.Create(oc)
			defer clf.Delete()
			clf.Create()

			g.By("create log producer")
			oc.SetupProject()
			appProj := oc.Namespace()
			err := oc.WithoutNamespace().Run("new-app").Args("-n", appProj, "-f", josnLogTemplate).Execute()
			o.Expect(err).NotTo(o.HaveOccurred())

			g.By("check logs in splunk")
			o.Expect(sp.AnyLogFound()).To(o.BeTrue())
		})

		// port=unknown - no data in BigQuery last 60 days
		g.It("Author:anli-Medium-56248-vector forward logs to splunk 8.2 over TLS - SkipVerify[CLO]", g.Label(labels.ComponentCLO, labels.OutputSplunk), func() {
			oc.SetupProject()
			splunkProject := oc.Namespace()
			keysPath := filepath.Join("/tmp/temp" + getRandomString())
			sp := splunk.NewServer(splunkProject, "splunk-https", func(s *splunk.SplunkPodServer) {
				s.AuthType = splunk.AuthTypeTlsServerOnly
				s.Version = "8.2"
				s.CaFile = keysPath + "/ca.crt"
				s.KeyFile = keysPath + "/server.key"
				s.CertFile = keysPath + "/server.crt"
			})
			// The secret used in CLF to splunk server
			clfSecret := splunk.NewSecret(splunkProject, "to-splunk-secret-56248", func(s *splunk.ToSplunkSecret) {
				s.HecToken = sp.HecToken
				s.CaFile = keysPath + "/fake_ca.crt"
			})

			josnLogTemplate := filepath.Join(loggingBaseDir, "generatelog", "container_json_log_template.json")

			g.By("generate fake certifate for testing")
			defer exec.Command("rm", "-r", keysPath).Output()
			err := os.MkdirAll(keysPath, 0o755)
			o.Expect(err).NotTo(o.HaveOccurred())
			_, err = oc.AsAdmin().WithoutNamespace().Run("extract").Args("cm/kube-root-ca.crt", "-n", clfSecret.Namespace, "--confirm", "--to="+keysPath).Output()
			o.Expect(err).NotTo(o.HaveOccurred())
			err = os.Rename(keysPath+"/ca.crt", clfSecret.CaFile)
			o.Expect(err).NotTo(o.HaveOccurred())
			cert := certificates.New(sp.ServiceName, sp.Namespace, sp.Passphrase)
			cert.Generate(oc, keysPath)

			g.By("Deploy splunk")
			defer sp.Destroy(oc)
			sp.Deploy(oc)

			g.By("create clusterlogforwarder")
			clf := observability.NewClusterLogForwarder(oc, "clf-56248", splunkProject).
				CollectFromApplicationLogs().
				CollectFromAuditLogs().
				CollectFromInfrastructureLogs().
				ToSplunk("splunk-serveronly.yaml",
					observability.WithURL(sp.ServiceURL()),
					observability.WithSecret(clfSecret.Name),
					observability.SkipVerify(),
				)
			defer clfSecret.Delete(oc)
			clfSecret.Create(oc)
			defer clf.Delete()
			clf.Create()

			g.By("create log producer")
			oc.SetupProject()
			appProj := oc.Namespace()
			err = oc.WithoutNamespace().Run("new-app").Args("-n", appProj, "-f", josnLogTemplate).Execute()
			o.Expect(err).NotTo(o.HaveOccurred())

			g.By("check logs in splunk")
			o.Expect(sp.AnyLogFound()).To(o.BeTrue())
		})

		// port=unknown - no data in BigQuery last 60 days
		g.It("Author:anli-Critical-54976-vector forward logs to splunk 9.0 over TLS - ServerOnly[CLO]", g.Label(labels.ComponentCLO, labels.OutputSplunk), func() {
			oc.SetupProject()
			splunkProject := oc.Namespace()
			keysPath := filepath.Join("/tmp/temp" + getRandomString())
			sp := splunk.NewServer(splunkProject, "splunk-https", func(s *splunk.SplunkPodServer) {
				s.AuthType = splunk.AuthTypeTlsServerOnly
				s.CaFile = keysPath + "/ca.crt"
				s.KeyFile = keysPath + "/server.key"
				s.CertFile = keysPath + "/server.crt"
			})
			// The secret used in CLF to splunk server
			clfSecret := splunk.NewSecret(splunkProject, "to-splunk-secret-55976", func(s *splunk.ToSplunkSecret) {
				s.HecToken = sp.HecToken
				s.CaFile = keysPath + "/ca.crt"
			})

			josnLogTemplate := filepath.Join(loggingBaseDir, "generatelog", "container_json_log_template.json")

			g.By("Generate certifcate for testing")
			defer exec.Command("rm", "-r", keysPath).Output()
			err := os.MkdirAll(keysPath, 0o755)
			o.Expect(err).NotTo(o.HaveOccurred())
			cert := certificates.New(sp.ServiceName, sp.Namespace, sp.Passphrase)
			cert.Generate(oc, keysPath)

			g.By("Deploy splunk")
			defer sp.Destroy(oc)
			sp.Deploy(oc)

			g.By("create clusterlogforwarder")
			clf := observability.NewClusterLogForwarder(oc, "clf-55976", splunkProject).
				CollectFromApplicationLogs().
				CollectFromAuditLogs().
				CollectFromInfrastructureLogs().
				ToSplunk("splunk-serveronly.yaml",
					observability.WithURL(sp.ServiceURL()),
					observability.WithSecret(clfSecret.Name),
				)
			defer clfSecret.Delete(oc)
			clfSecret.Create(oc)
			defer clf.Delete()
			clf.Create()

			g.By("create log producer")
			oc.SetupProject()
			appProj := oc.Namespace()
			err = oc.WithoutNamespace().Run("new-app").Args("-n", appProj, "-f", josnLogTemplate).Execute()
			o.Expect(err).NotTo(o.HaveOccurred())

			g.By("check logs in splunk")
			o.Expect(sp.AllTypeLogsFound()).To(o.BeTrue())
		})

		// port=unknown - no data in BigQuery last 60 days
		g.It("Author:anli-Medium-54978-vector forward logs to splunk 8.2 over TLS - Client Key Passphase[CLO]", g.Label(labels.ComponentCLO, labels.OutputSplunk), func() {
			oc.SetupProject()
			splunkProject := oc.Namespace()
			keysPath := filepath.Join("/tmp/temp" + getRandomString())
			sp := splunk.NewServer(splunkProject, "splunk-https", func(s *splunk.SplunkPodServer) {
				s.AuthType = splunk.AuthTypeTlsClientAuth
				s.Version = "8.2"
				s.CaFile = keysPath + "/ca.crt"
				s.KeyFile = keysPath + "/server.key"
				s.CertFile = keysPath + "/server.crt"
				s.Passphrase = "aosqetmp"
			})
			clfSecret := splunk.NewSecret(splunkProject, "to-splunk-secret-54978", func(s *splunk.ToSplunkSecret) {
				s.HecToken = sp.HecToken
				s.CaFile = keysPath + "/ca.crt"
				s.KeyFile = keysPath + "/client.key"
				s.CertFile = keysPath + "/client.crt"
				s.Passphrase = sp.Passphrase
			})
			clf := observability.NewClusterLogForwarder(oc, "clf-54978", splunkProject).
				CollectFromApplicationLogs().
				CollectFromAuditLogs().
				CollectFromInfrastructureLogs().
				ToSplunk("splunk-mtls-passphrase.yaml",
					observability.WithURL(sp.ServiceURL()),
					observability.WithSecret(clfSecret.Name),
				)

			josnLogTemplate := filepath.Join(loggingBaseDir, "generatelog", "container_json_log_template.json")

			g.By("Generate certifcate for testing")
			defer exec.Command("rm", "-r", keysPath).Output()
			err := os.MkdirAll(keysPath, 0o755)
			o.Expect(err).NotTo(o.HaveOccurred())
			cert := certificates.New(sp.ServiceName, sp.Namespace, sp.Passphrase)
			cert.Generate(oc, keysPath)

			g.By("Deploy splunk")
			defer sp.Destroy(oc)
			sp.Deploy(oc)

			g.By("create clusterlogforwarder")
			defer clfSecret.Delete(oc)
			clfSecret.Create(oc)
			defer clf.Delete()
			clf.Create()

			g.By("create log producer")
			oc.SetupProject()
			appProj := oc.Namespace()
			err = oc.WithoutNamespace().Run("new-app").Args("-n", appProj, "-f", josnLogTemplate).Execute()
			o.Expect(err).NotTo(o.HaveOccurred())

			g.By("check logs in splunk")
			o.Expect(sp.AnyLogFound()).To(o.BeTrue())
		})

		// port=unknown - no data in BigQuery last 60 days
		g.It("Author:anli-Medium-54979-vector forward logs to splunk 9.0 over TLS - ClientAuth[CLO]", g.Label(labels.ComponentCLO, labels.OutputSplunk), func() {
			oc.SetupProject()
			splunkProject := oc.Namespace()
			keysPath := filepath.Join("/tmp/temp" + getRandomString())
			sp := splunk.NewServer(splunkProject, "splunk-https", func(s *splunk.SplunkPodServer) {
				s.AuthType = splunk.AuthTypeTlsClientAuth
				s.CaFile = keysPath + "/ca.crt"
				s.KeyFile = keysPath + "/server.key"
				s.CertFile = keysPath + "/server.crt"
			})
			clfSecret := splunk.NewSecret(splunkProject, "to-splunk-secret-54979", func(s *splunk.ToSplunkSecret) {
				s.HecToken = sp.HecToken
				s.CaFile = keysPath + "/ca.crt"
				s.KeyFile = keysPath + "/client.key"
				s.CertFile = keysPath + "/client.crt"
			})
			clf := observability.NewClusterLogForwarder(oc, "clf-54979", splunkProject).
				CollectFromApplicationLogs().
				CollectFromAuditLogs().
				CollectFromInfrastructureLogs().
				ToSplunk("splunk-mtls.yaml",
					observability.WithURL(sp.ServiceURL()),
					observability.WithSecret(clfSecret.Name),
				)

			josnLogTemplate := filepath.Join(loggingBaseDir, "generatelog", "container_json_log_template.json")

			g.By("Generate certifcate for testing")
			defer exec.Command("rm", "-r", keysPath).Output()
			err := os.MkdirAll(keysPath, 0o755)
			o.Expect(err).NotTo(o.HaveOccurred())

			cert := certificates.New(sp.ServiceHost(), sp.Namespace, "")
			cert.Generate(oc, keysPath)

			g.By("Deploy splunk")
			defer sp.Destroy(oc)
			sp.Deploy(oc)

			g.By("create clusterlogforwarder")
			defer clfSecret.Delete(oc)
			clfSecret.Create(oc)
			defer clf.Delete()
			clf.Create()

			g.By("create log producer")
			oc.SetupProject()
			appProj := oc.Namespace()
			err = oc.WithoutNamespace().Run("new-app").Args("-n", appProj, "-f", josnLogTemplate).Execute()
			o.Expect(err).NotTo(o.HaveOccurred())

			g.By("check logs in splunk")
			o.Expect(sp.AnyLogFound()).To(o.BeTrue())
		})
	})

	g.Context("Splunk Custom Tenant", func() {
		g.BeforeEach(func() {
			nodes, err := oc.AdminKubeClient().CoreV1().Nodes().List(context.Background(), metav1.ListOptions{LabelSelector: "kubernetes.io/os=linux,kubernetes.io/arch=amd64"})
			if err != nil || len(nodes.Items) == 0 {
				g.Skip("Skip for the cluster doesn't have amd64 node")
			}

			loggingBaseDir = testdata.FixturePath("logging")
			DeployClusterLoggingOperator(oc)
		})

		// port=unknown - no data in BigQuery last 60 days
		g.It("Author:anli-High-71028-Forward logs to Splunk index by setting indexName[CLO]", g.Label(labels.ComponentCLO, labels.OutputSplunk), func() {
			oc.SetupProject()
			splunkProject := oc.Namespace()
			sp := splunk.NewServer(splunkProject, "default-http")
			indexName := "custom-index-" + getRandomString()
			compat_otp.By("Deploy splunk")
			defer sp.Destroy(oc)
			sp.Deploy(oc)
			errIndex := sp.CreateIndexes(oc, indexName)
			o.Expect(errIndex).NotTo(o.HaveOccurred())

			compat_otp.By("create log producer")
			oc.SetupProject()
			appProj := oc.Namespace()
			josnLogTemplate := filepath.Join(loggingBaseDir, "generatelog", "container_json_log_template.json")
			err := oc.WithoutNamespace().Run("new-app").Args("-n", appProj, "-f", josnLogTemplate).Execute()
			o.Expect(err).NotTo(o.HaveOccurred())

			clfSecret := splunk.NewSecret(splunkProject, "splunk-secret-71028", func(s *splunk.ToSplunkSecret) {
				s.HecToken = sp.HecToken
			})
			clf := observability.NewClusterLogForwarder(oc, "clf-71028", splunkProject).
				CollectFromApplicationLogs().
				CollectFromAuditLogs().
				CollectFromInfrastructureLogs().
				ToSplunk("splunk.yaml",
					observability.WithURL(sp.ServiceURL()),
					observability.WithSecret(clfSecret.Name),
					observability.WithIndex(indexName),
				)

			compat_otp.By("create clusterlogforwarder")
			defer clfSecret.Delete(oc)
			clfSecret.Create(oc)
			defer clf.Delete()
			clf.Create()

			compat_otp.By("check logs in splunk")
			for _, logType := range []string{"application", "audit", "infrastructure"} {
				o.Expect(sp.CheckLogs("index=\""+indexName+"\" log_type=\""+logType+"\"")).To(o.BeTrue(), "can't find "+logType+" logs in "+indexName+" index")
				r, e := sp.SearchLogs("index=\"main\" log_type=\"" + logType + "\"")
				o.Expect(e).NotTo(o.HaveOccurred())
				o.Expect(r.Results).Should(o.BeEmpty(), "find "+logType+" logs in default index, this is not expected")
			}
		})

		// port=unknown - no data in BigQuery last 60 days
		g.It("Author:qitang-High-71029-Forward logs to Splunk indexes by kubernetes.namespace_name[Slow][CLO]", g.Label(labels.ComponentCLO, labels.ExecSlow, labels.OutputSplunk), func() {
			compat_otp.By("create log producer")
			oc.SetupProject()
			appProj := oc.Namespace()
			josnLogTemplate := filepath.Join(loggingBaseDir, "generatelog", "container_json_log_template.json")
			err := oc.WithoutNamespace().Run("new-app").Args("-n", appProj, "-f", josnLogTemplate).Execute()
			o.Expect(err).NotTo(o.HaveOccurred())

			oc.SetupProject()
			splunkProject := oc.Namespace()
			sp := splunk.NewServer(splunkProject, "default-http")

			compat_otp.By("Deploy splunk")
			defer sp.Destroy(oc)
			sp.Deploy(oc)
			var indexes []string
			namespaces, err := oc.AdminKubeClient().CoreV1().Namespaces().List(context.Background(), metav1.ListOptions{})
			o.Expect(err).NotTo(o.HaveOccurred())
			for _, ns := range namespaces.Items {
				if ns.Name != "default" {
					indexes = append(indexes, ns.Name)
				}
			}
			errIndex := sp.CreateIndexes(oc, indexes...)
			o.Expect(errIndex).NotTo(o.HaveOccurred())

			clfSecret := splunk.NewSecret(splunkProject, "splunk-secret-71029", func(s *splunk.ToSplunkSecret) {
				s.HecToken = sp.HecToken
			})
			clf := observability.NewClusterLogForwarder(oc, "clf-71029", splunkProject).
				CollectFromApplicationLogs().
				CollectFromAuditLogs().
				CollectFromInfrastructureLogs().
				ToSplunk("splunk.yaml",
					observability.WithURL(sp.ServiceURL()),
					observability.WithSecret(clfSecret.Name),
					observability.WithIndex(`{.kubernetes.namespace_name||""}`),
				)

			compat_otp.By("create clusterlogforwarder")
			defer clfSecret.Delete(oc)
			clfSecret.Create(oc)
			defer clf.Delete()
			clf.Create()

			compat_otp.By("check logs in splunk")
			// not all of the projects in cluster have container logs, so here only check some of the projects
			// container logs should only be stored in the index named as it's Namespace name
			for _, index := range []string{appProj, "openshift-cluster-version", "openshift-dns", "openshift-ingress", "openshift-monitoring"} {
				o.Expect(sp.CheckLogs("index=\""+index+"\"")).To(o.BeTrue(), "can't find logs in "+index+" index")
				r, e := sp.SearchLogs("index=\"" + index + "\" kubernetes.namespace_name!=\"" + index + "\"")
				o.Expect(e).NotTo(o.HaveOccurred())
				o.Expect(r.Results).Should(o.BeEmpty(), "find logs from other namespaces in "+index+" index, this is not expected")
				r, e = sp.SearchLogs("index!=\"" + index + "\" kubernetes.namespace_name=\"" + index + "\"")
				o.Expect(e).NotTo(o.HaveOccurred())
				o.Expect(r.Results).Should(o.BeEmpty(), "find logs from project "+index+" in other indexes, this is not expected")
			}
			// audit logs and journal logs should be stored in the default index, which is named main
			for _, logType := range []string{"audit", "infrastructure"} {
				o.Expect(sp.CheckLogs("index=\"main\" log_type=\""+logType+"\"")).To(o.BeTrue(), "can't find "+logType+" logs in main index")
			}
		})

		// port=unknown - no data in BigQuery last 60 days
		g.It("Author:qitang-High-71031-Forward logs to Splunk indexes by openshift.labels[CLO]", g.Label(labels.ComponentCLO, labels.OutputSplunk), func() {
			compat_otp.By("create log producer")
			oc.SetupProject()
			appProj := oc.Namespace()
			josnLogTemplate := filepath.Join(loggingBaseDir, "generatelog", "container_json_log_template.json")
			err := oc.WithoutNamespace().Run("new-app").Args("-n", appProj, "-f", josnLogTemplate).Execute()
			o.Expect(err).NotTo(o.HaveOccurred())

			oc.SetupProject()
			splunkProject := oc.Namespace()
			sp := splunk.NewServer(splunkProject, "default-http")

			compat_otp.By("Deploy splunk")
			defer sp.Destroy(oc)
			sp.Deploy(oc)

			index := "multi_splunk-indexes_71031"
			errIndex := sp.CreateIndexes(oc, index)
			o.Expect(errIndex).NotTo(o.HaveOccurred())

			clfSecret := splunk.NewSecret(splunkProject, "splunk-secret-71031", func(s *splunk.ToSplunkSecret) {
				s.HecToken = sp.HecToken
			})
			// the filter must be in the initial spec, so wait for the collector pods
			// after the forwarder is created with it instead of during creation
			clf := observability.NewClusterLogForwarder(oc, "clf-71031", splunkProject, func(f *observability.ClusterLogForwarder) {
				f.WaitForPodReady = false
			}).
				CollectFromApplicationLogs().
				CollectFromAuditLogs().
				CollectFromInfrastructureLogs().
				ToSplunk("splunk.yaml",
					observability.WithURL(sp.ServiceURL()),
					observability.WithSecret(clfSecret.Name),
					observability.WithIndex(`{.openshift.labels.test||""}`),
				)

			compat_otp.By("create clusterlogforwarder")
			defer clfSecret.Delete(oc)
			clfSecret.Create(oc)
			defer clf.Delete()
			// The filter must be in the initial spec. Patching it in after create lets the first
			// collector rollout forward unlabeled logs, which land in the default index.
			filters := `[{"name": "labels", "type": "openshiftLabels", "openshiftLabels": {"test": "` + index + `"}}]`
			clf.Create("FILTERS="+filters, `FILTER_REFS=["labels"]`)
			clf.WaitForCollectorPodsReady()

			// sleep 10 seconds for collector pods to send logs to splunk
			time.Sleep(10 * time.Second)
			compat_otp.By("check logs in splunk")
			for _, logType := range []string{"infrastructure", "application", "audit"} {
				o.Expect(sp.CheckLogs("index=\""+index+"\" log_type=\""+logType+"\"")).To(o.BeTrue(), "can't find "+logType+" logs in "+index+" index")
			}

			for _, logType := range []string{"application", "infrastructure", "audit"} {
				r, e := sp.SearchLogs("index=\"main\" log_type=\"" + logType + "\"")
				o.Expect(e).NotTo(o.HaveOccurred())
				o.Expect(r.Results).Should(o.BeEmpty(), "find "+logType+" logs in default index, this is not expected")
			}
		})

		// port=unknown - no data in BigQuery last 60 days
		g.It("Author:qitang-Medium-71035-Forward logs to Splunk indexes by kubernetes.labels[CLO]", g.Label(labels.ComponentCLO, labels.OutputSplunk), func() {
			compat_otp.By("create log producer")
			oc.SetupProject()
			appProj := oc.Namespace()
			josnLogTemplate := filepath.Join(loggingBaseDir, "generatelog", "container_json_log_template.json")
			err := oc.WithoutNamespace().Run("new-app").Args("-n", appProj, "-f", josnLogTemplate, "-p", `LABELS={"test-logging": "logging-OCP_71035", "test.logging.io/logging.qe-test-label": "logging-OCP_71035"}`).Execute()
			o.Expect(err).NotTo(o.HaveOccurred())

			oc.SetupProject()
			splunkProject := oc.Namespace()
			sp := splunk.NewServer(splunkProject, "default-http")

			compat_otp.By("Deploy splunk")
			defer sp.Destroy(oc)
			sp.Deploy(oc)

			index := "logging-OCP_71035"
			errIndex := sp.CreateIndexes(oc, index)
			o.Expect(errIndex).NotTo(o.HaveOccurred())

			clfSecret := splunk.NewSecret(splunkProject, "splunk-secret-71035", func(s *splunk.ToSplunkSecret) {
				s.HecToken = sp.HecToken
			})
			clf := observability.NewClusterLogForwarder(oc, "clf-71035", splunkProject).
				CollectFromApplicationLogs().
				CollectFromAuditLogs().
				CollectFromInfrastructureLogs().
				ToSplunk("splunk.yaml",
					observability.WithURL(sp.ServiceURL()),
					observability.WithSecret(clfSecret.Name),
					observability.WithIndex(`{.kubernetes.labels."test.logging.io/logging.qe-test-label"||""}`),
				)

			compat_otp.By("create clusterlogforwarder")
			defer clfSecret.Delete(oc)
			clfSecret.Create(oc)
			defer clf.Delete()
			clf.Create()

			compat_otp.By("check logs in splunk")
			// logs from project appProj should be stored in 'logging-OCP_71035', other logs should be in default index
			o.Expect(sp.CheckLogs("index=\""+index+"\"")).To(o.BeTrue(), "can't find logs in "+index+" index")
			r, e := sp.SearchLogs("index=\"" + index + "\", kubernetes.namespace_name!=\"" + appProj + "\"")
			o.Expect(e).NotTo(o.HaveOccurred())
			o.Expect(r.Results).Should(o.BeEmpty(), "find logs from other namespaces in "+index+" index, this is not expected")
			r, e = sp.SearchLogs("index!=\"" + index + "\", kubernetes.namespace_name=\"" + appProj + "\"")
			o.Expect(e).NotTo(o.HaveOccurred())
			o.Expect(r.Results).Should(o.BeEmpty(), "find logs from project "+appProj+" in other indexes, this is not expected")

			for _, logType := range []string{"audit", "infrastructure"} {
				o.Expect(sp.CheckLogs("index=\"main\", log_type=\""+logType+"\"")).To(o.BeTrue(), "can't find "+logType+" logs in main index")
				r, e := sp.SearchLogs("index=\"" + index + "\", log_type=\"" + logType + "\"")
				o.Expect(e).NotTo(o.HaveOccurred())
				o.Expect(r.Results).Should(o.BeEmpty(), "find "+logType+" logs in "+index+" index, this is not expected")
			}
		})

		// port=unknown - no data in BigQuery last 60 days
		g.It("Author:anli-High-75234-logs fallback to default splunk index if template syntax can not be found[CLO]", g.Label(labels.ComponentCLO, labels.OutputSplunk), func() {
			compat_otp.By("create log producer")
			oc.SetupProject()
			appProj := oc.Namespace()
			josnLogTemplate := filepath.Join(loggingBaseDir, "generatelog", "container_json_log_template.json")
			err := oc.WithoutNamespace().Run("new-app").Args("-n", appProj, "-f", josnLogTemplate, "-p", "LABELS={\"test-logging\": \"logging-OCP-71322\"}").Execute()
			o.Expect(err).NotTo(o.HaveOccurred())

			oc.SetupProject()
			splunkProject := oc.Namespace()
			sp := splunk.NewServer(splunkProject, "default-http")

			compat_otp.By("Deploy splunk")
			defer sp.Destroy(oc)
			sp.Deploy(oc)
			o.Expect(sp.CreateIndexes(oc, appProj)).NotTo(o.HaveOccurred())
			// openshift-monitoring has pods on every cluster. The OLM namespace has none on a hosted cluster, where OLM runs in the control plane.
			o.Expect(sp.CreateIndexes(oc, "openshift-monitoring")).NotTo(o.HaveOccurred())

			clfSecret := splunk.NewSecret(splunkProject, "splunk-secret-71322", func(s *splunk.ToSplunkSecret) {
				s.HecToken = sp.HecToken
			})
			clf := observability.NewClusterLogForwarder(oc, "clf-71322", splunkProject).
				CollectFromApplicationLogs().
				CollectFromAuditLogs().
				CollectFromInfrastructureLogs().
				ToSplunk("splunk.yaml",
					observability.WithURL(sp.ServiceURL()),
					observability.WithSecret(clfSecret.Name),
					observability.WithIndex(`{.kubernetes.namespace_name||"main"}`),
				)

			compat_otp.By("create clusterlogforwarder")
			defer clfSecret.Delete(oc)
			clfSecret.Create(oc)
			defer clf.Delete()
			clf.Create()

			compat_otp.By("verify logs can are found in namespace_name index")
			allFound := true
			for _, logIndex := range []string{appProj, "openshift-monitoring"} {
				if sp.CheckLogs("index=" + logIndex) {
					e2e.Logf("found logs in index %s", logIndex)
				} else {
					e2e.Logf("can not find logs in index %s", logIndex)
					allFound = false
				}
			}
			o.Expect(allFound).To(o.BeTrue(), "can't find some logs in namespace_name index ")

			compat_otp.By("verify infra and audit logs are send to main index")
			allFound = true
			for _, logType := range []string{"audit", "infrastructure"} {
				if sp.CheckLogs(`index="main" log_type="` + logType + `"`) {
					e2e.Logf("found logs %s in index main", logType)
				} else {
					e2e.Logf("Can not find logs %s in index main ", logType)
					allFound = false
				}
			}
			o.Expect(allFound).To(o.BeTrue(), "can't find some type of logs in main index")
		})

		// port=unknown - no data in BigQuery last 60 days
		g.It("Author:anli-Critical-68303-mCLF Inputs.receiver.http multiple Inputs.receivers to splunk[CLO]", g.Label(labels.ComponentCLO, labels.OutputSplunk), func() {
			oc.SetupProject()
			clfNS := oc.Namespace()
			splunkProject := clfNS

			g.By("Deploy splunk server")
			sp := splunk.NewServer(splunkProject, "splunk-http")

			defer sp.Destroy(oc)
			sp.Deploy(oc)

			g.By("create clusterlogforwarder/instance")
			// The secret used in CLF to splunk server
			clfSecret := splunk.NewSecret(clfNS, "to-splunk-secret-68303", func(s *splunk.ToSplunkSecret) {
				s.HecToken = sp.HecToken
			})
			defer clfSecret.Delete(oc)
			clfSecret.Create(oc)
			clf := observability.NewClusterLogForwarder(oc, "http-to-splunk", clfNS, func(f *observability.ClusterLogForwarder) {
				f.SecretName = clfSecret.Name
				f.EnableMonitoring = true
			}).ToSplunk("httpserver-to-splunk.yaml",
				observability.WithURL(sp.ServiceURL()),
			)
			defer clf.Delete()
			clf.Create()

			g.By("send data to httpservers")
			o.Expect(postDataToHttpserver(oc, "https://"+clf.Name+"-httpserver1."+clfNS+".svc:8081", `{"test data" : "from httpserver1"}`)).To(o.BeTrue())
			o.Expect(postDataToHttpserver(oc, "https://"+clf.Name+"-httpserver2."+clfNS+".svc:8082", `{"test data" : "from httpserver2"}`)).To(o.BeTrue())
			o.Expect(postDataToHttpserver(oc, "https://"+clf.Name+"-httpserver3."+clfNS+".svc:8083", `{"test data" : "from httpserver3"}`)).To(o.BeTrue())

			g.By("check logs in splunk")
			o.Expect(sp.AuditLogFound()).To(o.BeTrue())
		})

		// port=unknown - no data in BigQuery last 60 days
		g.It("Author:anli-Medium-75386-ClusterLogForwarder input validation testing.[CLO]", g.Label(labels.ComponentCLO, labels.OutputSplunk), func() {
			oc.SetupProject()
			splunkProject := oc.Namespace()
			sp := splunk.NewServer(splunkProject, "default-http")

			compat_otp.By("Deploy splunk")
			defer sp.Destroy(oc)
			sp.Deploy(oc)

			clfSecret := splunk.NewSecret(splunkProject, "splunk-secret-75386", func(s *splunk.ToSplunkSecret) {
				s.HecToken = sp.HecToken
			})
			clf := observability.NewClusterLogForwarder(oc, "clf-75386", splunkProject).
				CollectFromApplicationLogs().
				CollectFromAuditLogs().
				CollectFromInfrastructureLogs().
				ToSplunk("splunk.yaml",
					observability.WithURL(sp.ServiceURL()),
					observability.WithSecret(clfSecret.Name),
					observability.WithIndex(`{.kubernetes.non_existing.key||""}`),
				)

			compat_otp.By("create clusterlogforwarder")
			defer clfSecret.Delete(oc)
			clfSecret.Create(oc)
			defer clf.Delete()
			clf.Create()

			compat_otp.By("update CLF to set invalid glob for namespace")
			patch := `[{"op":"add","path":"/spec/inputs","value":[{"name":"new-app","type":"application","application":{"excludes":[{"namespace":"invalid-name@"}],"includes":[{"namespace":"tes*t"}]}}]},{"op":"replace","path":"/spec/pipelines/0/inputRefs","value":["new-app"]}]`
			clf.Update("", patch, "--type=json")
			checkResource(oc, true, false, "globs must match", []string{"clusterlogforwarder.observability.openshift.io", clf.Name, "-n", clf.Namespace, "-ojsonpath={.status.inputConditions[0].message}"})

			compat_otp.By("update CLF to set invalid sources for infrastructure logs")
			patch = `[{"op":"replace","path":"/spec/inputs","value":[{"name":"selected-infra","type":"infrastructure","infrastructure":{"sources":["nodesd","containersf"]}}]},{"op":"replace","path":"/spec/pipelines/0/inputRefs","value":["selected-infra"]}]`
			outString, _ := clf.Patch(patch)
			o.Expect(strings.Contains(outString, `The ClusterLogForwarder "clf-75386" is invalid`)).To(o.BeTrue())
			o.Expect(strings.Contains(outString, `Unsupported value: "nodesd": supported values: "container", "node"`)).To(o.BeTrue())
			o.Expect(strings.Contains(outString, `Unsupported value: "containersf": supported values: "container", "node"`)).To(o.BeTrue())

			compat_otp.By("update CLF to set invalid sources for audit logs")
			patch = `[{"op":"replace","path":"/spec/pipelines/0/inputRefs","value":["selected-audit"]},{"op":"replace","path":"/spec/inputs","value":[{"name":"selected-audit","type":"audit","audit":{"sources":["nodess","containersf"]}}]}]`
			outString, _ = clf.Patch(patch)
			o.Expect(strings.Contains(outString, `The ClusterLogForwarder "clf-75386" is invalid`)).To(o.BeTrue())
			o.Expect(strings.Contains(outString, `Unsupported value: "nodess": supported values: "auditd", "kubeAPI", "openshiftAPI", "ovn"`)).To(o.BeTrue())
			o.Expect(strings.Contains(outString, `Unsupported value: "containersf": supported values: "auditd", "kubeAPI", "openshiftAPI", "ovn"`)).To(o.BeTrue())

			compat_otp.By("update CLF to use string as matchExpressions values")
			patch = `[{"op":"replace","path":"/spec/inputs/0/application","value":{"selector":{"matchExpressions":[{"key":"test.logging.io/logging.qe-test-label","operator":"Exists","values":"logging-71749-test-1"}]}}}]`
			outString, _ = clf.Patch(patch)
			o.Expect(strings.Contains(outString, `The ClusterLogForwarder "clf-75386" is invalid`)).To(o.BeTrue())
			o.Expect(strings.Contains(outString, `spec.inputs[0].application.selector.matchExpressions[0].values: Invalid value: "string"`)).To(o.BeTrue())
			o.Expect(strings.Contains(outString, `spec.inputs[0].application.selector.matchExpressions[0].values in body must be of type array: "string"`)).To(o.BeTrue())
		})

		// port=unknown - no data in BigQuery last 60 days
		g.It("Author:qitang-Medium-75390-CLF should be rejected and show error message if the filters are invalid[CLO]", g.Label(labels.ComponentCLO, labels.OutputSplunk), func() {
			oc.SetupProject()
			splunkProject := oc.Namespace()
			sp := splunk.NewServer(splunkProject, "default-http")

			compat_otp.By("Deploy splunk")
			defer sp.Destroy(oc)
			sp.Deploy(oc)

			clfSecret := splunk.NewSecret(splunkProject, "splunk-secret-75390", func(s *splunk.ToSplunkSecret) {
				s.HecToken = sp.HecToken
			})
			clf := observability.NewClusterLogForwarder(oc, "clf-75390", splunkProject).
				CollectFromApplicationLogs().
				CollectFromAuditLogs().
				CollectFromInfrastructureLogs().
				ToSplunk("splunk.yaml",
					observability.WithURL(sp.ServiceURL()),
					observability.WithSecret(clfSecret.Name),
				)

			compat_otp.By("create clusterlogforwarder")
			defer clfSecret.Delete(oc)
			clfSecret.Create(oc)
			defer clf.Delete()
			clf.Create()

			compat_otp.By("verfy clf without drop spec is rejected")
			patch := `[{"op":"add","path":"/spec/filters","value":[{"name":"drop-logs","type":"drop"}]},{"op":"add","path":"/spec/pipelines/0/filterRefs","value":["drop-logs"]}]`
			outString, _ := clf.Patch(patch)
			e2e.Logf("patch output:\n%s", outString)
			o.Expect(strings.Contains(outString, `The ClusterLogForwarder "clf-75390" is invalid:`)).To(o.BeTrue())
			o.Expect(strings.Contains(outString, `spec.filters[0]`)).To(o.BeTrue())
			o.Expect(strings.Contains(outString, `Additional type specific spec is required for the filter type`)).To(o.BeTrue())

			compat_otp.By("verfy clf with invalid drop fileds is rejected")
			patch = `[{"op":"add","path":"/spec/filters","value":[{"name":"drop-logs","type":"drop","drop":[{"test":[{"field":".kubernetes.labels.test.logging.io/logging.qe-test-label","matches":".+"}]}]}]},{"op":"add","path":"/spec/pipelines/0/filterRefs","value":["drop-logs"]}]`
			outString, _ = clf.Patch(patch)
			e2e.Logf("patch output:\n%s", outString)
			o.Expect(strings.Contains(outString, `The ClusterLogForwarder "clf-75390" is invalid:`)).To(o.BeTrue())
			o.Expect(strings.Contains(outString, `spec.filters[0].drop[0].test[0].field`)).To(o.BeTrue())
			o.Expect(strings.Contains(outString, `".kubernetes.labels.test.logging.io/logging.qe-test-label"`)).To(o.BeTrue())
			o.Expect(strings.Contains(outString, `spec.filters[0].drop[0].test[0].field in body should match '^(\.[a-zA-Z0-9_]+|\."[^"]+")(\.[a-zA-Z0-9_]+|\."[^"]+")*$`)).To(o.BeTrue())

			compat_otp.By("verify CLF without prune spec is rejected")
			patch = `[{"op":"add","path":"/spec/filters", "value": [{"name": "prune-logs", "type": "prune"}]},{"op":"add","path":"/spec/pipelines/0/filterRefs","value":["prune-logs"]}]`
			outString, _ = clf.Patch(patch)
			e2e.Logf("patch output:\n%s", outString)
			o.Expect(strings.Contains(outString, `The ClusterLogForwarder "clf-75390" is invalid:`)).To(o.BeTrue())
			o.Expect(strings.Contains(outString, `spec.filters[0]`)).To(o.BeTrue())
			o.Expect(strings.Contains(outString, `Additional type specific spec is required for the filter type`)).To(o.BeTrue())

			compat_otp.By("verify CLF with invalid prune value is rejected")
			patch = `[{"op":"add","path":"/spec/filters","value":[{"name":"prune-logs","type":"prune","prune":{"in":[".kubernetes.namespace_labels.pod-security.kubernetes.io/audit",".file",".kubernetes.annotations"]}}]},{"op":"add","path":"/spec/pipelines/0/filterRefs","value":["prune-logs"]}]`
			outString, _ = clf.Patch(patch)
			e2e.Logf("patch output:\n%s", outString)
			o.Expect(strings.Contains(outString, `The ClusterLogForwarder "clf-75390" is invalid:`)).To(o.BeTrue())
			o.Expect(strings.Contains(outString, `".kubernetes.namespace_labels.pod-security.kubernetes.io/audit"`)).To(o.BeTrue())
			o.Expect(strings.Contains(outString, `body should match '^(\.[a-zA-Z0-9_]+|\."[^"]+")(\.[a-zA-Z0-9_]+|\."[^"]+")*$'`)).To(o.BeTrue())

			compat_otp.By("verify filtersStatus show error when prune fields include .log_type, .message or .log_source")
			patch = `[{"op":"add","path":"/spec/filters","value":[{"name":"prune-logs","prune":{"in":[".log_type",".message",".log_source"]},"type":"prune"}]},{"op":"add","path":"/spec/pipelines/0/filterRefs","value":["prune-logs"]}]`
			clf.Update("", patch, "--type=json")
			checkResource(oc, true, false, `prune-logs: [[".log_type" ".message" ".log_source"] is/are required fields and must be removed from the`+" `in` list.]", []string{"clusterlogforwarder.observability.openshift.io", clf.Name, "-n", clf.Namespace, "-ojsonpath={.status.filterConditions[0].message}"})
			patch = `[{"op":"replace","path":"/spec/filters","value":[{"name":"prune-logs","prune":{"notIn":[".kubernetes",".\"@timestamp\"",".openshift",".hostname"]},"type":"prune"}]}]`
			clf.Update("", patch, "--type=json")
			checkResource(oc, true, false, `prune-logs: [[".log_source" ".log_type" ".message"] is/are required fields and must be included in`+" the `notIn` list.]", []string{"clusterlogforwarder.observability.openshift.io", clf.Name, "-n", clf.Namespace, "-ojsonpath={.status.filterConditions[0].message}"})
		})
		// port=unknown - no data in BigQuery last 60 days
		g.It("Author:anli-High-81855-Vector forward logs to Splunk - customized source[CLO]", g.Label(labels.ComponentCLO, labels.OutputSplunk), func() {
			oc.SetupProject()
			splunkProject := oc.Namespace()
			sp := splunk.NewServer(splunkProject, "default-http")
			// The secret used in CLF to splunk server
			clfSecret := splunk.NewSecret(splunkProject, "to-splunk-secret-81855", func(s *splunk.ToSplunkSecret) {
				s.HecToken = sp.HecToken
			})
			clf := observability.NewClusterLogForwarder(oc, "clf-81855", splunkProject).
				CollectFromApplicationLogs().
				CollectFromAuditLogs().
				CollectFromInfrastructureLogs().
				ToSplunk("splunk.yaml",
					observability.WithURL(sp.ServiceURL()),
					observability.WithSecret(clfSecret.Name),
					observability.WithIndex("main"),
				)

			josnLogTemplate := filepath.Join(loggingBaseDir, "generatelog", "container_json_log_template.json")

			g.By("Deploy splunk")
			defer sp.Destroy(oc)
			sp.Deploy(oc)

			g.By("create clusterlogforwarder")
			defer clfSecret.Delete(oc)
			clfSecret.Create(oc)
			defer clf.Delete()
			clf.Create()

			g.By("create log producer")
			oc.SetupProject()
			appProj := oc.Namespace()
			err := oc.WithoutNamespace().Run("new-app").Args("-n", appProj, "-f", josnLogTemplate).Execute()
			o.Expect(err).NotTo(o.HaveOccurred())

			g.By("check the default logs source in splunk")
			// For journal log: the source=comm name
			o.Expect(sp.CheckLogs("source IN (ovs-vswitchd,kubenswrapper,crio,system)")).To(o.BeTrue())
			// For container Logs:  source=projectName+podName+ContainerName
			o.Expect(sp.CheckLogs("source=" + appProj + "*")).To(o.BeTrue())
			// A hosted cluster has no audit logs of the API servers on its nodes.
			if !compat_otp.IsHypershiftHostedCluster(oc) {
				o.Expect(sp.CheckLogs("source=kubeAPI")).To(o.BeTrue())
				o.Expect(sp.CheckLogs("source=openshiftAPI")).To(o.BeTrue())
			}
			o.Expect(sp.CheckLogs("source=auditd")).To(o.BeTrue())

			patch := `[{"op": "add", "path": "/spec/outputs/0/splunk/source", "value": "{.log_type||\"logcollector\"}"}]`
			clf.Update("", patch, "--type=json")

			g.By("check customized logs source is logType in splunk")
			o.Expect(sp.CheckLogs("source=infrastructure")).To(o.BeTrue())
			o.Expect(sp.CheckLogs("source=application")).To(o.BeTrue())
			o.Expect(sp.CheckLogs("source=audit")).To(o.BeTrue())
		})
	})
})
