package helpers

import (
	"fmt"
	"os"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/util/version"
)

var knownVersions = []string{"6.0", "6.2", "6.5", "6.6", "6.7"}

var _ = Describe("LoggingVersionAtLeast", func() {
	BeforeEach(func() {
		original, wasSet := os.LookupEnv(envloggingTestVersion)
		DeferCleanup(func() {
			if wasSet {
				os.Setenv(envloggingTestVersion, original)
			} else {
				os.Unsetenv(envloggingTestVersion)
			}
		})
	})

	It("unset LOGGING_TEST_VERSION is treated as latest", func() {
		os.Unsetenv(envloggingTestVersion)
		Expect(LoggingVersionAtLeast(knownVersions[len(knownVersions)-1])).To(BeTrue())
	})

	for _, minVer := range knownVersions {
		for _, envVer := range knownVersions {
			minVer, envVer := minVer, envVer
			expected := !version.MustParseGeneric(envVer).LessThan(version.MustParseGeneric(minVer))
			It(fmt.Sprintf("LOGGING_TEST_VERSION=%s min=%s returns %v", envVer, minVer, expected), func() {
				os.Setenv(envloggingTestVersion, envVer)
				Expect(LoggingVersionAtLeast(minVer)).To(Equal(expected))
			})
		}
	}
})
