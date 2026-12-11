package google

import (
	"fmt"
	"slices"

	"github.com/cycloidio/inframap/errcode"
	"github.com/cycloidio/inframap/provider"
	tfdocGCP "github.com/cycloidio/tfdocs/providers/google"
	"github.com/cycloidio/tfdocs/resource"
)

// Provider is the Type that defines the interface 'provider.Interface'
type Provider struct {
	provider.NopProvider
}

var (
	usedAttributes = []string{
		"id",
		"direction",
		"target_tags",
		"source_tags",
		"tags",
	}
)

// Type returns the type of the implementation
func (a Provider) Type() provider.Type { return provider.Google }

// IsNode is true if the resource is a Node
func (a Provider) IsNode(resource string) bool {
	_, ok := nodeTypes[resource]
	return ok
}

// IsEdge is true if the resource is an Edge
func (a Provider) IsEdge(resource string) bool {
	_, ok := edgeTypes[resource]
	return ok
}

// Resource returns the resource information
func (a Provider) Resource(resource string) (*resource.Resource, error) {
	r, err := tfdocGCP.GetResource(resource)
	if err != nil {
		return nil, fmt.Errorf("could not get resource %q: %w", resource, errcode.ErrProviderNotFoundResource)
	}
	return r, nil
}

// DataSource returns the resource information
func (a Provider) DataSource(resource string) (*resource.Resource, error) {
	r, err := tfdocGCP.GetDataSource(resource)
	if err != nil {
		return nil, fmt.Errorf("could not get resource %q: %w", resource, errcode.ErrProviderNotFoundDataSource)
	}
	return r, nil
}

// ResourceInOutNodes returns the In, Out and Nodes of the rs based on the cfg
func (a Provider) ResourceInOutNodes(id, rs string, cfgs map[string]map[string]interface{}) ([]string, []string, []string) {
	var tagins, tagouts []string
	cfg := cfgs[id]
	if rs == "google_compute_firewall" {
		if direction, ok := cfg["direction"]; ok {
			if direction.(string) == "INGRESS" {
				tagouts = networkTags(cfg["target_tags"])
				tagins = networkTags(cfg["source_tags"])
			} else {
				tagins = networkTags(cfg["target_tags"])
			}
		}
	}

	// Once we know the tagins and tagouts we have to know
	// which resources have them to get the IDs of them
	var ins, outs []string
	for rsid, cfg := range cfgs {
		if id == rsid {
			// We ignore the resource we are in right now
			// because we want to know to which other resources
			// is it connected and not itself
			continue
		}
		ipvid, ok := cfg["id"]
		if !ok {
			// If the 'id' is not defined then it is HCL and
			// the HCLCanonicalKey should be present
			ipvid, ok = cfg[provider.HCLCanonicalKey]
			if !ok {
				// If it is also not present
				// we can ignore it as we cannot
				// reference it
				continue
			}
			// We need to fake it as a '${}' because that is
			// how it is expected from the caller
			// The .something is not important
			ipvid = fmt.Sprintf("${%s.something}", ipvid)
		}

		pvid, ok := ipvid.(string)
		if !ok {
			// If the ID is not an string
			// we continue
			continue
		}
		tags := networkTags(cfg["tags"])
		for _, in := range tagins {
			if slices.Contains(tags, in) {
				ins = append(ins, pvid)
			}
		}
		for _, out := range tagouts {
			if slices.Contains(tags, out) {
				outs = append(outs, pvid)
			}
		}
	}

	return ins, outs, nil
}

func networkTags(value interface{}) []string {
	values, _ := value.([]interface{})
	var tags []string
	for _, value := range values {
		if tag, ok := value.(string); ok {
			tags = append(tags, tag)
		}
	}
	return tags
}

// PreProcess will return extra edges to add them to the graph
// each element is an edge and for each edge we have the source
// and the target.
// [_][0] is the source of the edge
// [_][1] is the target of the edge
/*
step 1
======

we build a lookup table to store the firewalls ID associated to a tag

step 2
======

for each instance, we add to the edges result the relation between the tags and the list of
FW associated to this tags

*/
func (a Provider) PreProcess(cfg map[string]map[string]interface{}) [][]string {

	// fwTags will contain all the network tags present
	// and the firewall associated to it
	fwTags := make(map[string][]string, 0)

	edges := make([][]string, 0)

	// we build the lookup table
	for id, node := range cfg {
		for _, source := range networkTags(node["source_tags"]) {
			fwTags[source] = append(fwTags[source], id)
		}
		for _, target := range networkTags(node["target_tags"]) {
			fwTags[target] = append(fwTags[target], id)
		}
	}

	// add extra edges for each components with "tags" attributes
	for id, node := range cfg {
		for _, tag := range networkTags(node["tags"]) {
			for _, fw := range fwTags[tag] {
				edges = append(edges, []string{id, fw})
			}
		}
	}
	return edges
}

// UsedAttributes returns all the attributes that are
// required/used/needed on the providers, so when we have to
// prune we know what to keep
func (a Provider) UsedAttributes() []string {
	return usedAttributes
}
