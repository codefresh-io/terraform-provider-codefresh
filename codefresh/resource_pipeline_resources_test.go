package codefresh

import (
	"encoding/json"
	"reflect"
	"regexp"
	"testing"

	"github.com/codefresh-io/terraform-provider-codefresh/codefresh/cfclient"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestPipelineResourcesQuantityRegex(t *testing.T) {
	cpu := regexp.MustCompile(k8sCPUQuantityRegex)
	memory := regexp.MustCompile(k8sMemoryQuantityRegex)

	for _, v := range []string{"1", "0.5", ".5", "1.", "500m", "1.5m"} {
		if !cpu.MatchString(v) {
			t.Errorf("expected CPU quantity %q to be valid", v)
		}
	}
	for _, v := range []string{"", "1Gi", "m", "1M", "-1", "1 m"} {
		if cpu.MatchString(v) {
			t.Errorf("expected CPU quantity %q to be invalid", v)
		}
	}
	for _, v := range []string{"512Mi", "1Gi", "1.5Gi", "100Ki", ".5Gi"} {
		if !memory.MatchString(v) {
			t.Errorf("expected memory quantity %q to be valid", v)
		}
	}
	for _, v := range []string{"", "512", "512M", "1G", "1Ti", "500m", "Gi"} {
		if memory.MatchString(v) {
			t.Errorf("expected memory quantity %q to be invalid", v)
		}
	}
}

func TestPipelineResourcesValidation(t *testing.T) {
	s := pipelineResourcesSchema("").Elem.(*schema.Resource).Schema["requests"].Elem.(*schema.Resource).Schema
	if diags := s["cpu"].ValidateDiagFunc("500m", cty.Path{}); diags.HasError() {
		t.Errorf("unexpected error for valid CPU: %v", diags)
	}
	if diags := s["cpu"].ValidateDiagFunc("1Gi", cty.Path{}); !diags.HasError() {
		t.Error("expected error for invalid CPU")
	}
	if diags := s["memory"].ValidateDiagFunc("2Gi", cty.Path{}); diags.HasError() {
		t.Errorf("unexpected error for valid memory: %v", diags)
	}
	if diags := s["memory"].ValidateDiagFunc("2G", cty.Path{}); !diags.HasError() {
		t.Error("expected error for invalid memory")
	}
}

func TestExpandFlattenPipelineResources(t *testing.T) {
	cases := []struct {
		name     string
		raw      []interface{}
		expected *cfclient.Resources
	}{
		{name: "absent", raw: []interface{}{}, expected: nil},
		{name: "empty block", raw: []interface{}{nil}, expected: nil},
		{
			name: "empty nested blocks",
			raw: []interface{}{map[string]interface{}{
				"requests": []interface{}{nil},
				"limits":   []interface{}{map[string]interface{}{"cpu": "", "memory": ""}},
			}},
			expected: nil,
		},
		{
			name: "requests only",
			raw: []interface{}{map[string]interface{}{
				"requests": []interface{}{map[string]interface{}{"cpu": "500m", "memory": ""}},
				"limits":   []interface{}{},
			}},
			expected: &cfclient.Resources{Requests: &cfclient.CPUMemory{CPU: "500m"}},
		},
		{
			name: "requests and limits",
			raw: []interface{}{map[string]interface{}{
				"requests": []interface{}{map[string]interface{}{"cpu": "500m", "memory": "512Mi"}},
				"limits":   []interface{}{map[string]interface{}{"cpu": "2", "memory": "4Gi"}},
			}},
			expected: &cfclient.Resources{
				Requests: &cfclient.CPUMemory{CPU: "500m", Memory: "512Mi"},
				Limits:   &cfclient.CPUMemory{CPU: "2", Memory: "4Gi"},
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := expandPipelineResources(c.raw)
			if !reflect.DeepEqual(got, c.expected) {
				t.Fatalf("expand: expected %+v, got %+v", c.expected, got)
			}
			// flatten -> expand must round-trip
			flat := flattenPipelineResources(got)
			var raw []interface{}
			for _, m := range flat {
				item := map[string]interface{}{}
				for k, v := range m {
					var nested []interface{}
					for _, n := range v.([]map[string]interface{}) {
						nested = append(nested, n)
					}
					item[k] = nested
				}
				raw = append(raw, item)
			}
			if again := expandPipelineResources(raw); !reflect.DeepEqual(again, c.expected) {
				t.Fatalf("round trip: expected %+v, got %+v", c.expected, again)
			}
		})
	}
}

func TestMapResourceToPipelineResources(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourcePipeline().Schema, map[string]interface{}{
		"name": "project/pipeline",
		"spec": []interface{}{map[string]interface{}{
			"spec_template": []interface{}{map[string]interface{}{
				"repo":     "owner/repo",
				"path":     "./codefresh.yml",
				"revision": "main",
				"context":  "git",
			}},
			"resources": []interface{}{map[string]interface{}{
				"requests": []interface{}{map[string]interface{}{"cpu": "500m", "memory": "512Mi"}},
				"limits":   []interface{}{map[string]interface{}{"cpu": "2", "memory": "4Gi"}},
			}},
			"trigger": []interface{}{map[string]interface{}{
				"name": "push",
				"repo": "owner/repo",
				"resources": []interface{}{map[string]interface{}{
					"limits": []interface{}{map[string]interface{}{"memory": "8Gi"}},
				}},
			}},
			"cron_trigger": []interface{}{map[string]interface{}{
				"name":       "nightly",
				"expression": "0 0 * * *",
				"message":    "nightly",
				"resources": []interface{}{map[string]interface{}{
					"requests": []interface{}{map[string]interface{}{"cpu": "1"}},
				}},
			}},
		}},
	})

	pipeline, err := mapResourceToPipeline(d)
	if err != nil {
		t.Fatal(err)
	}

	expectedSpec := &cfclient.Resources{
		Requests: &cfclient.CPUMemory{CPU: "500m", Memory: "512Mi"},
		Limits:   &cfclient.CPUMemory{CPU: "2", Memory: "4Gi"},
	}
	if !reflect.DeepEqual(pipeline.Spec.Resources, expectedSpec) {
		t.Errorf("spec resources: expected %+v, got %+v", expectedSpec, pipeline.Spec.Resources)
	}
	expectedTrigger := &cfclient.Resources{Limits: &cfclient.CPUMemory{Memory: "8Gi"}}
	if !reflect.DeepEqual(pipeline.Spec.Triggers[0].Resources, expectedTrigger) {
		t.Errorf("trigger resources: expected %+v, got %+v", expectedTrigger, pipeline.Spec.Triggers[0].Resources)
	}
	expectedCron := &cfclient.Resources{Requests: &cfclient.CPUMemory{CPU: "1"}}
	if !reflect.DeepEqual(pipeline.Spec.CronTriggers[0].Resources, expectedCron) {
		t.Errorf("cron trigger resources: expected %+v, got %+v", expectedCron, pipeline.Spec.CronTriggers[0].Resources)
	}

	// JSON sent to the API must match the pipeline-manager schema.
	body, err := json.Marshal(pipeline.Spec)
	if err != nil {
		t.Fatal(err)
	}
	var spec map[string]interface{}
	if err := json.Unmarshal(body, &spec); err != nil {
		t.Fatal(err)
	}
	expectedJSON := map[string]interface{}{
		"requests": map[string]interface{}{"cpu": "500m", "memory": "512Mi"},
		"limits":   map[string]interface{}{"cpu": "2", "memory": "4Gi"},
	}
	if !reflect.DeepEqual(spec["resources"], expectedJSON) {
		t.Errorf("spec resources JSON: expected %v, got %v", expectedJSON, spec["resources"])
	}
	trigger := spec["triggers"].([]interface{})[0].(map[string]interface{})
	if !reflect.DeepEqual(trigger["resources"], map[string]interface{}{"limits": map[string]interface{}{"memory": "8Gi"}}) {
		t.Errorf("unexpected trigger resources JSON: %v", trigger["resources"])
	}
	cron := spec["cronTriggers"].([]interface{})[0].(map[string]interface{})
	if !reflect.DeepEqual(cron["resources"], map[string]interface{}{"requests": map[string]interface{}{"cpu": "1"}}) {
		t.Errorf("unexpected cron trigger resources JSON: %v", cron["resources"])
	}

	// Flattening the API model must reproduce the configured blocks.
	flat := flattenSpec(pipeline.Spec)[0]
	if got := flat["resources"].([]map[string]interface{})[0]["limits"]; !reflect.DeepEqual(got, []map[string]interface{}{{"cpu": "2", "memory": "4Gi"}}) {
		t.Errorf("unexpected flattened spec limits: %v", got)
	}
	triggerFlat := flat["trigger"].([]map[string]interface{})[0]["resources"].([]map[string]interface{})[0]
	if _, ok := triggerFlat["requests"]; ok {
		t.Errorf("trigger requests should not be set: %v", triggerFlat)
	}
}

func TestMapResourceToPipelineWithoutResources(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourcePipeline().Schema, map[string]interface{}{
		"name": "project/pipeline",
		"spec": []interface{}{map[string]interface{}{
			"spec_template": []interface{}{map[string]interface{}{
				"repo":     "owner/repo",
				"path":     "./codefresh.yml",
				"revision": "main",
				"context":  "git",
			}},
		}},
	})
	pipeline, err := mapResourceToPipeline(d)
	if err != nil {
		t.Fatal(err)
	}
	if pipeline.Spec.Resources != nil {
		t.Errorf("expected no resources, got %+v", pipeline.Spec.Resources)
	}
	body, _ := json.Marshal(pipeline.Spec)
	if regexp.MustCompile(`"resources"`).Match(body) {
		t.Errorf("resources must be omitted from the request: %s", body)
	}
	if _, ok := flattenSpec(pipeline.Spec)[0]["resources"]; ok {
		t.Error("resources must not be flattened when absent")
	}
}
