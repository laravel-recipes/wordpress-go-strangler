package wordpress

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Config is what the Go side reads from the site's wp-config.php: the
// define()d constants with literal string values, such as the salts, and the
// table prefix. wp-config.php stays the one place they're set.
type Config struct {
	Constants   map[string]string
	TablePrefix string
}

var (
	defineRe = regexp.MustCompile(`(?m)^\s*define\(\s*['"](\w+)['"]\s*,\s*(?:'((?:[^'\\]|\\.)*)'|"((?:[^"\\]|\\.)*)")\s*\)`)
	getenvRe = regexp.MustCompile(`(?m)^\s*define\(\s*['"](\w+)['"]\s*,\s*getenv\(\s*['"](\w+)['"]\s*\)\s*\)`)
	prefixRe = regexp.MustCompile(`(?m)^\s*\$table_prefix\s*=\s*['"](\w+)['"]`)
	unescape = strings.NewReplacer(`\\`, `\`, `\'`, `'`, `\"`, `"`)
)

// ReadConfig reads wp-config.php from the site root, or from the directory
// above it, where WordPress also looks.
func ReadConfig(root string) (*Config, error) {
	data, err := os.ReadFile(filepath.Join(root, "wp-config.php"))
	if os.IsNotExist(err) {
		data, err = os.ReadFile(filepath.Join(root, "..", "wp-config.php"))
	}
	if err != nil {
		return nil, err
	}

	config := &Config{Constants: map[string]string{}, TablePrefix: "wp_"}
	for _, m := range defineRe.FindAllStringSubmatch(string(data), -1) {
		config.Constants[m[1]] = unescape.Replace(m[2] + m[3])
	}
	// define( 'X', getenv( 'Y' ) ), as a site configured from the
	// environment writes it; an unset variable leaves X undefined here.
	for _, m := range getenvRe.FindAllStringSubmatch(string(data), -1) {
		if value := os.Getenv(m[2]); value != "" {
			config.Constants[m[1]] = value
		}
	}
	if m := prefixRe.FindStringSubmatch(string(data)); m != nil {
		config.TablePrefix = m[1]
	}
	// WordPress ignores a salt that is missing, left as the sample's
	// placeholder or shared with another salt, and uses one it generated
	// into wp_options instead. This layer doesn't, so such a site fails here.
	seen := map[string]string{}
	for _, first := range []string{"AUTH", "SECURE_AUTH", "LOGGED_IN", "NONCE"} {
		for _, second := range []string{"KEY", "SALT"} {
			name := first + "_" + second
			value := config.Constants[name]
			if value == "" || value == "put your unique phrase here" {
				return nil, fmt.Errorf("wp-config.php sets no usable %s", name)
			}
			if other, ok := seen[value]; ok {
				return nil, fmt.Errorf("wp-config.php gives %s and %s the same value", other, name)
			}
			seen[value] = name
		}
	}
	return config, nil
}
