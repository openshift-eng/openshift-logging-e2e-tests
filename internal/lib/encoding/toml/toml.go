// Package toml converts values from TOML to YAML.
package toml

import (
	"fmt"

	tomlparser "github.com/pelletier/go-toml/v2"
	sigsyaml "sigs.k8s.io/yaml"
)

// ToYAML parses a TOML document and returns its YAML representation. The
// output uses the same key ordering and value quoting as YAML generated
// directly from the same data with sigs.k8s.io/yaml.
func ToYAML(tomlContent string) (string, error) {
	var raw map[string]any
	if err := tomlparser.Unmarshal([]byte(tomlContent), &raw); err != nil {
		return "", fmt.Errorf("parsing TOML content: %w", err)
	}
	yamlContent, err := sigsyaml.Marshal(raw)
	if err != nil {
		return "", fmt.Errorf("converting TOML content to YAML: %w", err)
	}
	return string(yamlContent), nil
}
