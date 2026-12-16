package toml

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("ToYAML", func() {
	// config mirrors the vector.toml shape of a collector configuration:
	// sections for sinks/transforms, plain and quoted values, SECRET[...]
	// references, interpolation markers, string arrays and a triple-quoted
	// multiline string.
	const config = `[transforms.output_kafka_app_remap]
type = "remap"
inputs = ["application"]
source = '''
.kubernetes.namespace_name = "test"
'''

[sinks.output_kafka_app]
type = "kafka"
inputs = ["output_kafka_app_remap"]
bootstrap_servers = "broker1-kafka.svc.messaging.cluster.local:9092"
topic = "{{ _internal.kafka_topic }}"

[sinks.output_kafka_app.auth]
strategy = "bearer"
token = "SECRET[kubernetes_secret.logcollector-token/token]"

[sinks.output_kafka_app.buffer]
type = "disk"
max_size = 268435488
when_full = "block"

[sinks.output_kafka_app.tls]
enabled = true
min_tls_version = "VersionTLS12"
ciphersuites = "ECDHE-ECDSA-CHACHA20-POLY1305,ECDHE-RSA-CHACHA20-POLY1305"
key_file = "/var/run/ocp-collector/secrets/vector-kafka/tls.key"

[sources.application]
type = "kubernetes_logs"
use_apiserver_cache = true
rotate_wait_secs = 5
include_paths_glob_patterns = ["/var/log/pods/default_*/*/*", "/var/log/pods/kube*_*/*/*"]
exclude_paths_glob_patterns = ["/var/log/pods/*/*/*.tmp"]
`

	It("converts sections to nested maps with sorted keys", func() {
		out, err := ToYAML(config)
		Expect(err).NotTo(HaveOccurred())
		Expect(out).To(Equal(`sinks:
  output_kafka_app:
    auth:
      strategy: bearer
      token: SECRET[kubernetes_secret.logcollector-token/token]
    bootstrap_servers: broker1-kafka.svc.messaging.cluster.local:9092
    buffer:
      max_size: 268435488
      type: disk
      when_full: block
    inputs:
    - output_kafka_app_remap
    tls:
      ciphersuites: ECDHE-ECDSA-CHACHA20-POLY1305,ECDHE-RSA-CHACHA20-POLY1305
      enabled: true
      key_file: /var/run/ocp-collector/secrets/vector-kafka/tls.key
      min_tls_version: VersionTLS12
    topic: '{{ _internal.kafka_topic }}'
    type: kafka
sources:
  application:
    exclude_paths_glob_patterns:
    - /var/log/pods/*/*/*.tmp
    include_paths_glob_patterns:
    - /var/log/pods/default_*/*/*
    - /var/log/pods/kube*_*/*/*
    rotate_wait_secs: 5
    type: kubernetes_logs
    use_apiserver_cache: true
transforms:
  output_kafka_app_remap:
    inputs:
    - application
    source: |
      .kubernetes.namespace_name = "test"
    type: remap
`))
	})

	It("rejects invalid TOML", func() {
		_, err := ToYAML("not [valid toml")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("parsing TOML content"))
	})
})
