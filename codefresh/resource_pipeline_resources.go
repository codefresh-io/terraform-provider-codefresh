package codefresh

import (
	"github.com/codefresh-io/terraform-provider-codefresh/codefresh/cfclient"
	"github.com/codefresh-io/terraform-provider-codefresh/codefresh/internal/schemautil"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// Kubernetes quantity formats accepted by pipeline-manager for spec/trigger resources.
const (
	k8sCPUQuantityRegex    = `^(?:\d+(?:\.\d*)?|\.\d+)(?:[m])?$`
	k8sMemoryQuantityRegex = `^(?:\d+(?:\.\d*)?|\.\d+)[KMG]i$`
)

func pipelineCPUMemorySchema(description string) *schema.Schema {
	return &schema.Schema{
		Description: description,
		Type:        schema.TypeList,
		Optional:    true,
		MaxItems:    1,
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"cpu": {
					Description: "CPU quantity in Kubernetes format, e.g. `1`, `0.5` or `500m`.",
					Type:        schema.TypeString,
					Optional:    true,
					ValidateDiagFunc: schemautil.StringMatchesRegExp(
						k8sCPUQuantityRegex,
						schemautil.WithSummary("Invalid CPU quantity"),
						schemautil.WithDetailFormat("The CPU quantity %q is invalid (must match %q)."),
					),
				},
				"memory": {
					Description: "Memory quantity in Kubernetes format, e.g. `512Mi` or `2Gi` (one of the `Ki`, `Mi`, `Gi` units is required).",
					Type:        schema.TypeString,
					Optional:    true,
					ValidateDiagFunc: schemautil.StringMatchesRegExp(
						k8sMemoryQuantityRegex,
						schemautil.WithSummary("Invalid memory quantity"),
						schemautil.WithDetailFormat("The memory quantity %q is invalid (must match %q)."),
					),
				},
			},
		},
	}
}

// pipelineResourcesSchema returns the schema for the `resources` block used by
// the pipeline spec, its git triggers and its cron triggers.
func pipelineResourcesSchema(description string) *schema.Schema {
	return &schema.Schema{
		Description: description,
		Type:        schema.TypeList,
		Optional:    true,
		MaxItems:    1,
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"requests": pipelineCPUMemorySchema("The minimum amount of CPU and memory requested for the build."),
				"limits":   pipelineCPUMemorySchema("The maximum amount of CPU and memory the build is allowed to use."),
			},
		},
	}
}

func expandPipelineCPUMemory(raw interface{}) *cfclient.CPUMemory {
	list, ok := raw.([]interface{})
	if !ok || len(list) == 0 || list[0] == nil {
		return nil
	}
	m := list[0].(map[string]interface{})
	res := &cfclient.CPUMemory{}
	if v, ok := m["cpu"].(string); ok {
		res.CPU = v
	}
	if v, ok := m["memory"].(string); ok {
		res.Memory = v
	}
	if *res == (cfclient.CPUMemory{}) {
		return nil
	}
	return res
}

// expandPipelineResources converts the value of a `resources` block into the API model.
// It returns nil when the block is absent or empty.
func expandPipelineResources(raw interface{}) *cfclient.Resources {
	list, ok := raw.([]interface{})
	if !ok || len(list) == 0 || list[0] == nil {
		return nil
	}
	m := list[0].(map[string]interface{})
	res := &cfclient.Resources{
		Requests: expandPipelineCPUMemory(m["requests"]),
		Limits:   expandPipelineCPUMemory(m["limits"]),
	}
	if res.Requests == nil && res.Limits == nil {
		return nil
	}
	return res
}

func flattenPipelineCPUMemory(cm *cfclient.CPUMemory) []map[string]interface{} {
	if cm == nil || *cm == (cfclient.CPUMemory{}) {
		return nil
	}
	return []map[string]interface{}{
		{
			"cpu":    cm.CPU,
			"memory": cm.Memory,
		},
	}
}

// flattenPipelineResources converts the API model into the value of a `resources` block.
// It returns nil when there is nothing to set.
func flattenPipelineResources(r *cfclient.Resources) []map[string]interface{} {
	if r == nil {
		return nil
	}
	requests := flattenPipelineCPUMemory(r.Requests)
	limits := flattenPipelineCPUMemory(r.Limits)
	if requests == nil && limits == nil {
		return nil
	}
	m := map[string]interface{}{}
	if requests != nil {
		m["requests"] = requests
	}
	if limits != nil {
		m["limits"] = limits
	}
	return []map[string]interface{}{m}
}
