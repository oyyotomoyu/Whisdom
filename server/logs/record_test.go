package logs

import "testing"

func TestValidateStatus(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{StatusInfo, StatusWarning, StatusError} {
		if err := validateStatus(ok); err != nil {
			t.Errorf("validateStatus(%q): %v", ok, err)
		}
	}
	for _, bad := range []string{"", "INFO", "debug", "critical", " info"} {
		if err := validateStatus(bad); err == nil {
			t.Errorf("validateStatus(%q) should fail", bad)
		}
	}
}
