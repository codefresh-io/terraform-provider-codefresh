package codefresh

import (
	"testing"

	"github.com/codefresh-io/terraform-provider-codefresh/codefresh/cfclient"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func encryptedVar(key, value string) cfclient.Variable {
	return cfclient.Variable{Key: key, Value: value, Encrypted: true}
}

func findVariable(t *testing.T, vars []cfclient.Variable, key string) cfclient.Variable {
	t.Helper()
	for _, v := range vars {
		if v.Key == key {
			return v
		}
	}
	t.Fatalf("variable %q not found in %v", key, vars)
	return cfclient.Variable{}
}

// Unit Testing
func TestMapPipelineToResourceEncryptedVariables(t *testing.T) {
	pipeline := cfclient.Pipeline{
		Metadata: cfclient.Metadata{Name: "project/pipeline"},
		Spec: cfclient.Spec{
			Variables: []cfclient.Variable{
				encryptedVar("IMPORTED", encryptedValueMask),
				encryptedVar("MANAGED", encryptedValueMask),
				encryptedVar("BLANK", encryptedValueMask),
				encryptedVar("DECRYPTED", "changed-in-ui"),
			},
			Triggers:     []cfclient.Trigger{{Name: "trigger", Type: "git", Variables: []cfclient.Variable{encryptedVar("TRIGGER_SECRET", encryptedValueMask)}}},
			CronTriggers: []cfclient.CronTrigger{{Name: "cron", Type: "cron", Variables: []cfclient.Variable{encryptedVar("CRON_SECRET", "decrypted")}}},
		},
	}

	// IMPORTED and trigger variables have no prior value (import / added outside Terraform),
	// BLANK has an empty prior value, as written to state by previous provider versions.
	d := schema.TestResourceDataRaw(t, resourcePipeline().Schema, map[string]interface{}{
		"name": "project/pipeline",
		"spec": []interface{}{map[string]interface{}{
			"encrypted_variables": map[string]interface{}{"MANAGED": "secret", "BLANK": "", "DECRYPTED": "secret"},
		}},
	})

	if err := mapPipelineToResource(pipeline, d); err != nil {
		t.Fatal(err)
	}

	expected := map[string]string{
		"spec.0.encrypted_variables.IMPORTED":                   encryptedValueMask,
		"spec.0.encrypted_variables.MANAGED":                    "secret",
		"spec.0.encrypted_variables.BLANK":                      encryptedValueMask,
		"spec.0.encrypted_variables.DECRYPTED":                  "changed-in-ui",
		"spec.0.trigger.0.encrypted_variables.TRIGGER_SECRET":   encryptedValueMask,
		"spec.0.cron_trigger.0.encrypted_variables.CRON_SECRET": "decrypted",
	}
	for path, want := range expected {
		if got := d.Get(path).(string); got != want {
			t.Errorf("%s: got %q, want %q", path, got, want)
		}
	}

	// The masked value must be sent back on update, so the API keeps the existing secret
	updated, err := mapResourceToPipeline(d)
	if err != nil {
		t.Fatal(err)
	}
	if v := findVariable(t, updated.Spec.Variables, "IMPORTED"); v.Value != encryptedValueMask || !v.Encrypted {
		t.Errorf("IMPORTED sent as %+v, want masked encrypted value", v)
	}
}

func TestMapProjectToResourceEncryptedVariables(t *testing.T) {
	project := &cfclient.Project{
		ProjectName: "project",
		Variables: []cfclient.Variable{
			encryptedVar("IMPORTED", encryptedValueMask),
			encryptedVar("MANAGED", encryptedValueMask),
			encryptedVar("BLANK", encryptedValueMask),
			encryptedVar("DECRYPTED", "changed-in-ui"),
		},
	}

	d := schema.TestResourceDataRaw(t, resourceProject().Schema, map[string]interface{}{
		"name":                "project",
		"encrypted_variables": map[string]interface{}{"MANAGED": "secret", "BLANK": "", "DECRYPTED": "secret"},
	})

	if err := mapProjectToResource(project, d); err != nil {
		t.Fatal(err)
	}

	expected := map[string]string{"IMPORTED": encryptedValueMask, "MANAGED": "secret", "BLANK": encryptedValueMask, "DECRYPTED": "changed-in-ui"}
	for k, want := range expected {
		if got := d.Get("encrypted_variables." + k).(string); got != want {
			t.Errorf("%s: got %q, want %q", k, got, want)
		}
	}

	if v := findVariable(t, mapResourceToProject(d).Variables, "IMPORTED"); v.Value != encryptedValueMask || !v.Encrypted {
		t.Errorf("IMPORTED sent as %+v, want masked encrypted value", v)
	}
}
